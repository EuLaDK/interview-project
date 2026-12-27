package knowledge

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

var errRelationConflict = errors.New("关系或需求版本已变化，请刷新图谱后核对")
var errRelationDenied = errors.New("当前角色无权执行该操作")

type proposal struct {
	Source, Target, Kind, Evidence string
	SourceVersion, TargetVersion   int
}

var kindNames = map[string]string{"CONTAINS": "包含", "DEPENDS": "依赖", "IMPLEMENTS": "实现", "SOURCE": "来源", "CONFLICT": "冲突", "REPLACES": "替代"}

func registerReview(api *gin.RouterGroup, db *gorm.DB) {
	api.POST("/relations", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[proposal](ctx)
		if !ok {
			return
		}
		input.Evidence = strings.TrimSpace(input.Evidence)
		if input.Source == input.Target || input.SourceVersion < 1 || input.TargetVersion < 1 || kindNames[input.Kind] == "" || !httpapi.Valid(input.Evidence, 2000) {
			httpapi.Fail(ctx, 400, "INVALID", "请选择两条不同的正式需求、关系类别并填写依据")
			return
		}
		var id int64
		err := withProjectLock(ctx, db, false, func(tx *gorm.DB, pid, uid string) error {
			// 用同一条语句核对两端版本及项目归属，不能用另一项目的同名编号接边。
			result := tx.Raw(`INSERT INTO app.relations(project_id,source,source_version,target,target_version,kind,evidence,origin,confirmed,proposed_by,proposed_at)
              SELECT src.project_id,src.code,src.version,dst.code,dst.version,?,?,'MANUAL',false,?,now()
              FROM app.requirements src JOIN app.requirements dst ON dst.project_id=src.project_id
              WHERE src.project_id=? AND src.code=? AND src.version=? AND src.status='CONFIRMED'
              AND dst.code=? AND dst.version=? AND dst.status='CONFIRMED' ON CONFLICT DO NOTHING RETURNING id`,
				input.Kind, input.Evidence, uid, pid, input.Source, input.SourceVersion, input.Target, input.TargetVersion).Scan(&id)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errRelationConflict
			}
			return nil
		})
		if !reviewError(ctx, err) {
			ctx.JSON(201, gin.H{"id": id})
		}
	})
	api.POST("/relations/:id/review", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct{ Action, Reason string }](ctx)
		if !ok {
			return
		}
		id, parseErr := strconv.ParseInt(ctx.Param("id"), 10, 64)
		input.Reason = strings.TrimSpace(input.Reason)
		if parseErr != nil || id < 1 || (input.Action != "CONFIRM" && input.Action != "REJECT" && input.Action != "RETIRE") || (input.Action != "CONFIRM" && !httpapi.Valid(input.Reason, 1000)) {
			httpapi.Fail(ctx, 400, "INVALID", "请核对操作并填写驳回或停用理由")
			return
		}
		err := withProjectLock(ctx, db, true, func(tx *gorm.DB, pid, uid string) error {
			// 将旧状态放在 WHERE 中，两个审批人同时操作时仅有一人能改变状态。
			const condition = ` WHERE project_id=? AND id=? AND origin='MANUAL' AND valid_until IS NULL AND confirmed=?`
			var result *gorm.DB
			if input.Action == "CONFIRM" {
				// 即使旧提议还留在列表里，也只能确认两端仍然有效的版本。
				result = tx.Exec(`UPDATE app.relations rel SET confirmed=true,confirmed_by=?,valid_from=now()`+condition+`
                  AND EXISTS (SELECT 1 FROM app.requirements src JOIN app.requirements dst ON dst.project_id=src.project_id
                    WHERE src.project_id=rel.project_id AND src.code=rel.source AND src.version=rel.source_version
                    AND dst.code=rel.target AND dst.version=rel.target_version
                    AND src.status='CONFIRMED' AND dst.status='CONFIRMED')`, uid, pid, id, false)
			} else {
				result = tx.Exec(`UPDATE app.relations SET closed_by=?,valid_until=now(),close_reason=?`+condition, uid, input.Reason, pid, id, input.Action == "RETIRE")
			}
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errRelationConflict
			}
			if input.Action == "REJECT" {
				return nil
			}
			return AdvanceRevision(tx, input.Action, "", id)
		})
		if !reviewError(ctx, err) {
			ctx.JSON(200, gin.H{"ok": true})
		}
	})
}

func withProjectLock(ctx *gin.Context, db *gorm.DB, review bool, action func(*gorm.DB, string, string) error) error {
	return db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
		pid, uid := project.Current(tx), ctx.GetString("userID")
		if err := tx.Exec("SELECT id FROM app.projects WHERE id=? FOR UPDATE", pid).Error; err != nil {
			return err
		}
		var role string
		if err := tx.Raw("SELECT role FROM app.project_members WHERE project_id=? AND user_id=? FOR SHARE", pid, uid).Scan(&role).Error; err != nil {
			return err
		}
		if !permission.CanApprove(role) && (review || role != "Member") {
			return errRelationDenied
		}
		return action(tx, pid, uid)
	})
}

func reviewError(ctx *gin.Context, err error) bool {
	switch err {
	case errRelationConflict:
		httpapi.Fail(ctx, 409, "RELATION_CONFLICT", err.Error())
	case errRelationDenied:
		httpapi.Fail(ctx, 403, "FORBIDDEN", err.Error())
	default:
		return httpapi.DatabaseError(ctx, err)
	}
	return true
}
