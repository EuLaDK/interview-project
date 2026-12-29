package github

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"regexp"
	"strings"
	"time"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type event struct {
	CheckKey  string    `json:"checkKey,omitempty"`
	PullURL   string    `json:"pullUrl"`
	Outcome   string    `json:"outcome"`
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Version   int       `json:"version"`
	Criterion int       `json:"criterion"`
	Kind      string    `json:"kind"`
	Note      string    `json:"note"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
	TaskID    int64     `json:"taskId"`
}

type submission struct {
	PullURL, Outcome   string
	Version, Criterion int
	LastID             int64
	Kind, Note         string
	CreateTask         bool
}

var forbidden = errors.New("acceptance permission denied")
var stale = errors.New("acceptance data changed")
var missing = errors.New("missing evidence")

// 手工关联只接受 GitHub 的 PR 页面。服务器不访问成员提交的外部链接。
var pullLink = regexp.MustCompile(`^https://github\.com/[a-zA-Z0-9-]{1,39}/[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,99}/pull/[1-9][0-9]{0,17}$`)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("/requirements/:id/acceptance/summary", summarizeAcceptance(db))
	api.GET("/acceptance", func(ctx *gin.Context) {
		conn := db.WithContext(ctx.Request.Context())
		events := []event{}
		err := conn.Raw(`SELECT e.id,r.code,e.version,e.criterion,e.kind,e.note,coalesce(u.email,'GitHub') AS author,e.created_at,e.task_id,e.pull_url,e.outcome,e.check_key
            FROM app.acceptance_events e JOIN app.requirements r ON r.id=e.requirement_id
            LEFT JOIN app.users u ON u.id=e.author WHERE r.project_id=? ORDER BY e.id DESC`, project.Current(conn)).Scan(&events).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, events)
		}
	})
	api.POST("/requirements/:id/acceptance", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[submission](ctx)
		if !ok {
			return
		}
		input.PullURL = strings.TrimSuffix(strings.TrimSpace(input.PullURL), "/")
		if input.PullURL != "" && (!pullLink.MatchString(input.PullURL) || input.Kind == "PASS" || input.Kind == "RETURN") {
			httpapi.Fail(ctx, 400, "INVALID", "请填写有效的 GitHub PR 页面链接，仅证据可以关联 PR")
			return
		}
		if input.Outcome != "" && ((input.Kind != "CI" && input.Kind != "TEST" && input.Kind != "MANUAL") ||
			(input.Outcome != "SUCCESS" && input.Outcome != "FAILURE" && input.Outcome != "UNKNOWN")) {
			httpapi.Fail(ctx, 400, "INVALID", "请检查证据结果")
			return
		}
		switch input.Kind {
		case "CODE", "TEST", "CI", "MANUAL", "PASS", "RETURN":
		default:
			httpapi.Fail(ctx, 400, "INVALID", "未知的验收类型")
			return
		}
		if !httpapi.Valid(input.Note, 4000) || input.Criterion < 0 || input.Version < 1 || (input.CreateTask && input.Kind != "RETURN") {
			httpapi.Fail(ctx, 400, "INVALID", "请核对标准、证据或处理意见")
			return
		}
		err := db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
			return record(tx, ctx.GetString("userID"), ctx.Param("id"), input)
		})
		switch err {
		case nil:
			ctx.JSON(201, gin.H{"ok": true})
		case forbidden:
			httpapi.Fail(ctx, 403, "FORBIDDEN", "只有项目负责人能通过或退回验收")
		case stale:
			httpapi.Fail(ctx, 409, "STALE", "需求或验收记录已更新，请重新核对")
		case missing:
			httpapi.Fail(ctx, 409, "MISSING_EVIDENCE", "请先补充针对本项标准的证据，单独的 CI 状态不足以验收")
		default:
			httpapi.DatabaseError(ctx, err)
		}
	})
}

func record(tx *gorm.DB, user, code string, input submission) error {
	scope := project.Current(tx)
	// 与合并投递串行，保证先合并后关联、先关联后合并都能生成一次待验收记录。
	lock := "SELECT id FROM app.projects WHERE id=? FOR SHARE"
	if input.PullURL != "" {
		// 同一个 PR 可能对应多条需求，关联时也要和其他标准的证据写入互斥。
		lock = "SELECT id FROM app.projects WHERE id=? FOR UPDATE"
	}
	if err := tx.Exec(lock, scope).Error; err != nil {
		return err
	}
	var role string
	if err := tx.Raw("SELECT role FROM app.project_members WHERE project_id=? AND user_id=? FOR SHARE", scope, user).Scan(&role).Error; err != nil {
		return err
	}
	decision := input.Kind == "PASS" || input.Kind == "RETURN"
	if role == "" || role == "Viewer" || (decision && role != "Owner") {
		return forbidden
	}
	// 锁住当前需求后再读取最后一条记录，两个页面同时提交时只有先提交的一方能成功。
	var card struct{ ID, Title string }
	result := tx.Raw(`SELECT id,title FROM app.requirements WHERE project_id=? AND code=? AND version=?
        AND status='CONFIRMED' AND jsonb_array_length(acceptance_criteria)>? FOR UPDATE`, scope, code, input.Version, input.Criterion).Scan(&card)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return stale
	}
	var current struct {
		LastID   int64
		Evidence bool
	}
	// 退回后需要重新提交证据。CI 成功只表示流水线运行成功，无法证明某条标准得到覆盖。
	if err := tx.Raw(`WITH history AS (
          SELECT id,kind,pull_url,outcome FROM app.acceptance_events
          WHERE requirement_id=? AND version=? AND criterion=?
        ), latest AS (
          SELECT DISTINCT ON (pull_url,kind) outcome FROM history
          WHERE kind IN ('CODE','TEST','MANUAL')
          AND id > coalesce((SELECT max(id) FROM history WHERE kind='RETURN'),0)
          ORDER BY pull_url,kind,id DESC
        )
        SELECT coalesce(max(id),0) AS last_id,
          EXISTS (SELECT 1 FROM latest WHERE outcome IN ('','SUCCESS')) AS evidence
        FROM history`, card.ID, input.Version, input.Criterion).Scan(&current).Error; err != nil {
		return err
	}
	if current.LastID != input.LastID {
		return stale
	}
	if input.Kind == "PASS" && !current.Evidence {
		return missing
	}
	var taskID *int64
	if input.CreateTask {
		title := fmt.Sprintf("验收整改 · %s · 第 %d 项", card.Title, input.Criterion+1)
		var id int64
		if err := tx.Raw(`INSERT INTO app.tasks(project_id,code,source_version,title,status) VALUES (?,?,?,?,'待处理') RETURNING id`, scope, code, input.Version, title).Scan(&id).Error; err != nil {
			return err
		}
		taskID = &id
	}
	// 任务和结论共用一个事务，避免重试时出现孤立的整改任务。
	err := tx.Exec(`INSERT INTO app.acceptance_events(requirement_id,version,criterion,kind,note,author,task_id,pull_url,outcome)
        VALUES (?,?,?,?,?,?,?,?,?)`, card.ID, input.Version, input.Criterion, input.Kind, input.Note, user, taskID, input.PullURL, input.Outcome).Error
	if err != nil || input.PullURL == "" {
		return err
	}
	if err := attachChecks(tx, scope, input.PullURL); err != nil {
		return err
	}
	return markMerged(tx, scope, input.PullURL)
}
