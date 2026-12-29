package analysis

import (
	"errors"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

var errRecheck = errors.New("目标需求已变化或报告不能复核，请核对当前版本后重新提交")

func registerRecheck(api *gin.RouterGroup, db *gorm.DB) {
	api.POST("/analyses/:report/recheck", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			ExpectedVersion     int
			ExpectedBaseVersion *int
		}](c)
		if !ok {
			return
		}
		var id string
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			// 与发布保持一致的锁顺序。重复点击或响应丢失时，同一旧报告只创建一份后继。
			pid := project.Current(tx)
			if err := tx.Exec("SELECT id FROM app.projects WHERE id=? FOR UPDATE", pid).Error; err != nil {
				return err
			}
			if err := lockMember(tx, c, false); err != nil || c.IsAborted() {
				return err
			}
			previous, err := Find(tx, c.Param("report"), true)
			if err != nil {
				return err
			}
			if previous.Version != input.ExpectedVersion || (previous.Status != "STALE" && previous.Status != "FAILED") {
				return errRecheck
			}
			base := previous.Base
			if input.ExpectedBaseVersion != nil {
				base = *input.ExpectedBaseVersion
			}
			var successor struct {
				ID   string
				Base int
			}
			if err := tx.Raw("SELECT 'A-'||id::text AS id,(report->>'baseVersion')::int AS base FROM app.analyses WHERE project_id=? AND report->>'previousReport'=? LIMIT 1", pid, previous.ID).Scan(&successor).Error; err != nil {
				return err
			}
			if successor.ID != "" {
				if successor.Base != base {
					return errRecheck
				}
				id = successor.ID
				return nil
			}
			var card struct {
				Version             int
				Status, Description string
			}
			if err := tx.Raw("SELECT version,status,description FROM app.requirements WHERE project_id=? AND code=? FOR SHARE", pid, previous.Requirement).Scan(&card).Error; err != nil {
				return err
			}
			if base < 1 || card.Version != base || (base != previous.Base && (card.Status != "CONFIRMED" || card.Description == previous.Proposal)) {
				return errRecheck
			}
			// 不复制旧执行组、批准或处理意见。重新分析完成后用户可以对照来源差异。
			next := &project.Report{Requirement: previous.Requirement, Base: base, Version: 1, Proposal: previous.Proposal, PreviousReport: previous.ID,
				Status: "QUEUED", Findings: []project.Finding{}, Groups: []project.Group{}}
			if err := create(tx, next, c.GetString("email")); err != nil {
				return err
			}
			id = next.ID
			return nil
		})
		if c.IsAborted() {
			return
		}
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			httpapi.Fail(c, 404, "NOT_FOUND", "报告不可见或不存在")
		case errors.Is(err, errRecheck):
			httpapi.Fail(c, 409, "RECHECK_CONFLICT", err.Error())
		default:
			if !httpapi.DatabaseError(c, err) {
				c.JSON(202, gin.H{"analysisId": id})
			}
		}
	})
}
