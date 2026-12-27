package knowledge

import (
	"database/sql"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/document"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	registerReview(api, db)
	api.GET("/relations/:code", func(ctx *gin.Context) {
		code := ctx.Param("code")
		version, err := strconv.Atoi(ctx.Query("version"))
		if err != nil || version < 1 {
			httpapi.Fail(ctx, 400, "INVALID", "请指定需求版本")
			return
		}
		var currentVersion int
		var decision string
		var documents []document.Reference
		relations := []Relation{}
		// 一次读取期间若发生审批，不能让当前文档和旧的需求边出现在同一视图。
		err = db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
			pid := project.Current(tx)
			result := tx.Raw(`SELECT req.version FROM app.requirements req
              JOIN app.requirement_versions rev ON req.id=rev.requirement_id
              WHERE req.project_id=? AND req.code=? AND rev.version=?`, pid, code, version).Scan(&currentVersion)
			if result.Error != nil || result.RowsAffected == 0 {
				return result.Error
			}
			current := currentVersion == version
			if err := tx.Raw(`SELECT id,source,source_version,target,target_version,kind,evidence,origin,confirmed,valid_until IS NOT NULL AS historical,
              (SELECT email FROM app.users WHERE id=proposed_by) AS proposer,
              (SELECT email FROM app.users WHERE id=confirmed_by) AS reviewer,
              (SELECT email FROM app.users WHERE id=closed_by) AS closed_by,close_reason
              FROM app.relations WHERE project_id=? AND ((source=? AND source_version=?) OR (target=? AND target_version=?))
              AND (NOT ? OR valid_until IS NULL OR origin='MANUAL') ORDER BY source,target,source_version DESC,target_version DESC,kind,id DESC`,
				pid, code, version, code, version, current).Scan(&relations).Error; err != nil {
				return err
			}
			// 决策表只含用户同意公开的摘要。不要从私人访谈表取回答或备注。
			if err := tx.Raw("SELECT decision FROM app.interview_decisions WHERE project_id=? AND code=?", pid, code).Scan(&decision).Error; err != nil {
				return err
			}
			var readErr error
			documents, readErr = document.References(tx, ctx.GetString("userID"), code, version, current)
			return readErr
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if httpapi.DatabaseError(ctx, err) {
			return
		}
		if currentVersion == 0 {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到该需求版本")
			return
		}
		ctx.JSON(200, gin.H{"currentVersion": currentVersion, "relations": relations, "documents": documents, "decision": decision})
	})
}
