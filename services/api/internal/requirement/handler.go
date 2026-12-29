package requirement

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strconv"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	registerInterview(api, db)
	registerSearch(api, db)
	registerConversations(api, db)
	registerIndexStatus(api, db)
	handle := func(ctx *gin.Context) {
		conn := db.WithContext(ctx.Request.Context())
		if ctx.Request.Method == "GET" && ctx.Request.URL.Query().Has("version") {
			values := ctx.QueryArray("version")
			version, err := strconv.ParseInt(ctx.Query("version"), 10, 64)
			if err != nil || version < 1 || len(values) != 1 {
				httpapi.Fail(ctx, 400, "INVALID", "请指定一个有效的需求版本")
				return
			}
			// 通过当前需求和成员资格定位快照。历史版本缺失时不能回退到当前正文。
			var record RequirementVersion
			result := conn.Raw(`SELECT v.* FROM app.requirement_versions v
                JOIN app.requirements r ON r.id=v.requirement_id
                JOIN app.project_members m ON m.project_id=r.project_id
                WHERE r.project_id=? AND m.user_id=? AND r.code=? AND v.version=? AND v.version<=r.version`,
				project.Current(conn), ctx.GetString("userID"), ctx.Param("id"), version).Scan(&record)
			if httpapi.DatabaseError(ctx, result.Error) {
				return
			}
			if result.RowsAffected != 1 {
				httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到该修订版")
				return
			}
			ctx.JSON(200, record.card())
			return
		}
		cards, err := Cards(conn)
		if err == nil && ctx.Request.Method == "GET" {
			err = Delivery(conn, cards)
		}
		if httpapi.DatabaseError(ctx, err) {
			return
		}
		id := ctx.Param("id")
		if id != "" && cards[id].ID == "" {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到需求")
			return
		}
		if ctx.Request.Method == "GET" {
			ctx.JSON(200, cards[id])
			return
		}
		card := Draft(ctx, &project.Project{Cards: cards})
		// 判断这条请求链是否已经被中止 用来短路当前中间件逻辑，避免在已经被拒绝的请求上继续做无用甚至危险的后续逻辑
		if ctx.IsAborted() {
			return
		}
		err = conn.Transaction(func(tx *gorm.DB) error {
			if id == "" {
				// 更新项目行自动加锁。同一项目并发建卡不会撞号，其他项目可独立从 001 开始。
				return createDraft(tx, &card)
			}
			// 和审批保持相同的加锁顺序。先锁项目，再改需求和报告，避免并发提交互相等待。
			if err := tx.Exec("SELECT id FROM app.projects WHERE id=? FOR UPDATE", project.Current(tx)).Error; err != nil {
				return err
			}
			if err := Save(tx, card); err != nil {
				return err
			}
			return tx.Exec(`UPDATE app.analyses SET report=jsonb_set(jsonb_set(report,'{status}','"STALE"'),'{groups,0,status}','"STALE"')
              WHERE project_id=? AND report->>'requirementId'=? AND report->>'status' IN ('READY','WAITING')`, project.Current(tx), id).Error
		})
		if errors.Is(err, ErrConflict) {
			httpapi.Conflict(ctx, card.Version)
			return
		}
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(ctx.Writer.Status(), card)
		}
	}
	api.POST("/requirements", handle)
	api.GET("/requirements/:id", handle)
	api.PATCH("/requirements/:id", handle)
}

func createDraft(tx *gorm.DB, card *project.Card) error {
	var number int
	if err := tx.Raw("UPDATE app.projects SET last_requirement=last_requirement+1 WHERE id=? RETURNING last_requirement", project.Current(tx)).Scan(&number).Error; err != nil {
		return err
	}
	card.ID = fmt.Sprintf("REQ-%03d", number)
	return Save(tx, *card)
}
