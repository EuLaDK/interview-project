package requirement

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type citation struct {
	Code    string `json:"code"`
	Version int    `json:"version"`
}

type conversation struct {
	ID        int64      `json:"id"`
	Author    string     `json:"author"`
	Question  string     `json:"question"`
	CreatedAt time.Time  `json:"createdAt"`
	Sources   []citation `json:"sources" gorm:"serializer:json"`
}

func validAudience(a string) bool {
	return a == "personal" || a == "project" || a == "supplement" || a == "selected"
}

var invalidRecipients = errors.New("指定成员不在当前项目、重复或未填写")

// 指定成员必须全部匹配。静默忽略一个无效地址会使参与者交集变大。
func recipientIDs(db *gorm.DB, uid, audience string, emails []string) ([]string, error) {
	if audience != "selected" && len(emails) == 0 {
		return nil, nil
	}
	if audience != "selected" || len(emails) == 0 {
		return nil, invalidRecipients
	}
	for i, email := range emails {
		emails[i] = strings.ToLower(strings.TrimSpace(email))
	}
	var ids []string
	err := db.Raw(`SELECT m.user_id FROM app.project_members m JOIN app.users u ON u.id=m.user_id
 WHERE m.project_id=? AND m.user_id<>? AND u.email IN ? ORDER BY m.user_id`, project.Current(db), uid, emails).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if len(ids) != len(emails) {
		return nil, invalidRecipients
	}
	return ids, nil
}

func audienceError(c *gin.Context, err error) bool {
	if errors.Is(err, invalidRecipients) {
		httpapi.Fail(c, 400, "INVALID_RECIPIENTS", err.Error())
		return true
	}
	return httpapi.DatabaseError(c, err)
}

// 任一来源失效时隐藏整条问答，不能通过问题、排序或剩余片段猜测受限来源。
func canRecall(refs []citation, versions map[string]int) bool {
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref.Code] || ref.Version < 1 || versions[ref.Code] != ref.Version {
			return false
		}
		seen[ref.Code] = true
	}
	return len(refs) > 0 && len(refs) <= 3
}

func registerConversations(api *gin.RouterGroup, db *gorm.DB) {
	api.POST("/conversations", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Question, Audience string
			Confirmed          bool
			Sources            []citation
			Recipients         []string
		}](c)
		if !ok {
			return
		}
		if !httpapi.Valid(input.Question, 300) || !validAudience(input.Audience) || ((input.Audience == "project" || input.Audience == "selected") && !input.Confirmed) {
			httpapi.Fail(c, 400, "INVALID", "请检查问题并确认共享范围")
			return
		}
		conn := db.WithContext(c.Request.Context())
		uid := c.GetString("userID")
		ids, err := recipientIDs(conn, uid, input.Audience, input.Recipients)
		if audienceError(c, err) {
			return
		}
		_, versions, err := searchSources(conn, uid, input.Audience, ids...)
		if audienceError(c, err) {
			return
		}
		if !canRecall(input.Sources, versions) {
			httpapi.Fail(c, 409, "STALE", "引用已变化或不在可见范围，请重新提问")
			return
		}
		refs, err := json.Marshal(input.Sources)
		if httpapi.DatabaseError(c, err) {
			return
		}
		var id int64
		err = conn.Transaction(func(conn *gorm.DB) error {
			result := conn.Raw(`INSERT INTO app.conversations(project_id,author_id,audience,question,sources)
 SELECT project_id,user_id,?,?,?::jsonb FROM app.project_members WHERE project_id=? AND user_id=? AND role<>'Viewer' RETURNING id`,
				input.Audience, input.Question, string(refs), project.Current(conn), uid).Scan(&id)
			if result.Error != nil || id == 0 {
				return result.Error
			}
			if len(ids) == 0 {
				return nil
			}
			add := conn.Exec(`INSERT INTO app.conversation_recipients(project_id,conversation_id,user_id)
 SELECT project_id,?,user_id FROM app.project_members WHERE project_id=? AND user_id IN ?`, id, project.Current(conn), ids)
			if add.Error != nil {
				return add.Error
			}
			if add.RowsAffected != int64(len(ids)) {
				return invalidRecipients
			}
			return nil
		})
		if audienceError(c, err) {
			return
		}
		if id == 0 {
			httpapi.Fail(c, 403, "FORBIDDEN", "当前无权保存问答")
			return
		}
		c.JSON(201, gin.H{"id": id})
	})
	api.GET("/conversations", func(c *gin.Context) {
		audience := c.Query("audience")
		if !validAudience(audience) {
			httpapi.Fail(c, 400, "INVALID", "请选择会话范围")
			return
		}
		conn := db.WithContext(c.Request.Context())
		uid := c.GetString("userID")
		var rows []conversation
		// 受众与作者过滤必须在 LIMIT 之前完成，私人记录不应影响他人的结果条数。
		err := conn.Raw(`SELECT h.id,h.question,h.sources,h.created_at,u.email AS author
 FROM app.conversations h JOIN app.users u ON u.id=h.author_id
 JOIN app.project_access m ON m.project_id=h.project_id AND m.user_id=?
 WHERE h.project_id=? AND h.audience=? AND (h.audience='project' OR NOT m.inherited) AND (h.audience='project' OR h.author_id=? OR
 (h.audience='selected' AND EXISTS(SELECT 1 FROM app.conversation_recipients r
 WHERE r.project_id=h.project_id AND r.conversation_id=h.id AND r.user_id=?)))
 ORDER BY h.id DESC LIMIT 30`, uid, project.Current(conn), audience, uid, uid).Scan(&rows).Error
		if httpapi.DatabaseError(c, err) {
			return
		}
		_, versions, err := searchSources(conn, uid, audience)
		if httpapi.DatabaseError(c, err) {
			return
		}
		items := []conversation{}
		for _, row := range rows {
			if canRecall(row.Sources, versions) {
				items = append(items, row)
			}
		}
		c.JSON(200, items)
	})
}
