package requirement

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type interview struct {
	Preview *interviewPreview `json:"preview,omitempty"`
	Version int               `json:"version"`
	Goal    string            `json:"goal"`
	Rule    string            `json:"rule"`
	Test    string            `json:"test"`
	Notes   string            `json:"notes"`
}

func registerInterview(api *gin.RouterGroup, db *gorm.DB) {
	group := api.Group("/interview")
	group.POST("/guide", func(ctx *gin.Context) { guideInterview(ctx, db.WithContext(ctx.Request.Context())) })
	registerDiscussions(group, db)
	group.GET("", func(c *gin.Context) {
		conn := db.WithContext(c.Request.Context())
		var row struct {
			Version int
			Answers string
		}
		result := conn.Raw(`SELECT version,answers FROM app.private_interviews
			JOIN app.project_members USING(project_id,user_id)
			WHERE project_id=? AND user_id=?`, project.Current(conn), c.GetString("userID")).Scan(&row)
		if httpapi.DatabaseError(c, result.Error) {
			return
		}
		var data interview
		if result.RowsAffected > 0 && httpapi.DatabaseError(c, json.Unmarshal([]byte(row.Answers), &data)) {
			return
		}
		data.Version = row.Version
		c.JSON(200, data)
	})
	group.PUT("", func(c *gin.Context) {
		data, ok := httpapi.Bind[interview](c)
		if !ok {
			return
		}
		if data.Version < 0 || !validAnswers(data.Goal, data.Rule, data.Test) || utf8.RuneCountInString(data.Notes) > 12000 || (data.Preview != nil && !data.Preview.validLength()) {
			httpapi.Fail(c, 400, "INVALID", "请检查访谈内容长度")
			return
		}
		conn := db.WithContext(c.Request.Context())
		pid, uid := project.Current(conn), c.GetString("userID")
		body, err := json.Marshal(data)
		if httpapi.DatabaseError(c, err) {
			return
		}
		err = conn.Transaction(func(tx *gorm.DB) error {
			if data.Version == 0 {
				if err := tx.Exec("INSERT INTO app.private_interviews(project_id,user_id) VALUES(?,?) ON CONFLICT DO NOTHING", pid, uid).Error; err != nil {
					return err
				}
			}
			return updateInterview(tx, uid, data.Version, string(body))
		})
		if interviewError(c, err) {
			return
		}
		data.Version++
		c.JSON(200, data)
	})
	group.POST("/publish", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Version                                 int
			Confirmed                               bool
			Title, Description, Criterion, Decision string
		}](c)
		if !ok {
			return
		}
		if !input.Confirmed || input.Version < 1 || !httpapi.Valid(input.Title, 160) || !httpapi.Valid(input.Description, 12000) || !httpapi.Valid(input.Criterion, 12000) || !httpapi.Valid(input.Decision, 12000) {
			httpapi.Fail(c, 400, "INVALID", "请核对全部公开内容并确认发布")
			return
		}
		card := project.Card{Title: strings.TrimSpace(input.Title), Description: strings.TrimSpace(input.Description), Criteria: []string{strings.TrimSpace(input.Criterion)}, Status: "DRAFT", Version: 1}
		uid := c.GetString("userID")
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			// 先消费该版访谈，防止重复点击生成多份草稿。项目记录只取用户确认的字段。
			if err := updateInterview(tx, uid, input.Version, "{}"); err != nil {
				return err
			}
			if err := createDraft(tx, &card); err != nil {
				return err
			}
			return tx.Exec("INSERT INTO app.interview_decisions(project_id,code,author_id,decision) VALUES(?,?,?,?)", project.Current(tx), card.ID, uid, strings.TrimSpace(input.Decision)).Error
		})
		if !interviewError(c, err) {
			c.JSON(201, card)
		}
	})
	group.GET("/decisions", func(c *gin.Context) {
		conn := db.WithContext(c.Request.Context())
		type decision struct {
			Code      string    `json:"code"`
			Decision  string    `json:"decision"`
			Author    string    `json:"author"`
			CreatedAt time.Time `json:"createdAt"`
		}
		items := []decision{}
		err := conn.Raw(`SELECT d.code,d.decision,u.email AS author,d.created_at FROM app.interview_decisions d
 JOIN app.users u ON u.id=d.author_id WHERE d.project_id=? ORDER BY d.created_at DESC,d.code`, project.Current(conn)).Scan(&items).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, items)
		}
	})
}

func updateInterview(tx *gorm.DB, uid string, version int, body string) error {
	result := tx.Exec(`UPDATE app.private_interviews SET answers=?::jsonb,version=version+1
 WHERE project_id=? AND user_id=? AND version=? AND (answers <> '{}'::jsonb OR ?::jsonb <> '{}'::jsonb)`, body, project.Current(tx), uid, version, body)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}

func interviewError(c *gin.Context, err error) bool {
	if errors.Is(err, ErrConflict) {
		httpapi.Fail(c, 409, "VERSION_CONFLICT", "访谈已更新或发布，请保留输入后重新打开。")
		return true
	}
	return httpapi.DatabaseError(c, err)
}
