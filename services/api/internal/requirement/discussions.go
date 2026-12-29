package requirement

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type discussionSummary struct {
	ID      int64     `json:"id"`
	Goal    string    `json:"goal"`
	SavedAt time.Time `json:"savedAt"`
}

func registerDiscussions(group *gin.RouterGroup, db *gorm.DB) {
	group.GET("/discussions", func(ctx *gin.Context) {
		conn := db.WithContext(ctx.Request.Context())
		items := []discussionSummary{}
		err := conn.Raw(`SELECT id, answers->>'goal' AS goal,saved_at FROM app.interview_discussions
            JOIN app.project_members USING(project_id,user_id)
            WHERE project_id=? AND user_id=? ORDER BY id DESC`, project.Current(conn), ctx.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	})
	move := func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct{ Version int }](ctx)
		if !ok {
			return
		}
		if input.Version < 1 {
			httpapi.Fail(ctx, 400, "INVALID", "请先保存当前访谈")
			return
		}
		var id int64
		if value := ctx.Param("id"); value != "" {
			var err error
			id, err = strconv.ParseInt(value, 10, 64)
			if err != nil || id < 1 {
				httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到该讨论")
				return
			}
		}
		var data interview
		conn := db.WithContext(ctx.Request.Context())
		err := conn.Transaction(func(tx *gorm.DB) error {
			pid, uid := project.Current(tx), ctx.GetString("userID")
			// 锁住当前版本，避免同一人多个标签页同时恢复不同的讨论，或覆盖刚发布的访谈。
			var current string
			row := tx.Raw(`SELECT answers::text FROM app.private_interviews WHERE project_id=? AND user_id=? AND version=? FOR UPDATE`, pid, uid, input.Version).Scan(&current)
			if row.Error != nil {
				return row.Error
			}
			if row.RowsAffected == 0 {
				return ErrConflict
			}
			next := "{}"
			if id != 0 {
				// 只允许取回自己的讨论。后续写入若失败，事务会把取出的讨论一起恢复。
				result := tx.Raw(`DELETE FROM app.interview_discussions WHERE project_id=? AND user_id=? AND id=? RETURNING answers::text`, pid, uid, id).Scan(&next)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return gorm.ErrRecordNotFound
				}
			}
			if current != "{}" {
				if err := tx.Exec("INSERT INTO app.interview_discussions(project_id,user_id,answers) VALUES(?,?,?::jsonb)", pid, uid, current).Error; err != nil {
					return err
				}
			}
			if err := json.Unmarshal([]byte(next), &data); err != nil {
				return err
			}
			data.Version = input.Version + 1
			return updateInterview(tx, uid, input.Version, next)
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到该讨论")
			return
		}
		if !interviewError(ctx, err) {
			ctx.JSON(200, data)
		}
	}
	group.POST("/discussions", move)
	group.POST("/discussions/:id/resume", move)
}
