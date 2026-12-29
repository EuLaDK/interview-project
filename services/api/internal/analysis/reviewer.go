package analysis

import (
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
	"time"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func assignReviewer(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Email           *string
			ExpectedVersion int
		}](c)
		if !ok {
			return
		}
		if input.Email == nil || input.ExpectedVersion < 1 {
			httpapi.Fail(c, 400, "INVALID", "请指定接收人和执行组版本")
			return
		}
		target := strings.ToLower(strings.TrimSpace(*input.Email))
		conflict := errors.New("执行组或接收人权限已变化，请核对最新状态")
		var report *project.Report
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			pid := project.Current(tx)
			if err := tx.Exec("SELECT id FROM app.projects WHERE id=? FOR SHARE", pid).Error; err != nil {
				return err
			}
			if err := lockMember(tx, c, true); err != nil || c.IsAborted() {
				return err
			}
			var err error
			report, err = Find(tx, c.Param("report"), true)
			if err != nil {
				return err
			}
			if len(report.Groups) != 1 || report.Groups[0].ID != c.Param("group") {
				return gorm.ErrRecordNotFound
			}
			group := &report.Groups[0]
			if group.Version != input.ExpectedVersion || (report.Status != "WAITING" && report.Status != "READY") {
				return conflict
			}
			if target != "" {
				result := tx.Exec(`SELECT m.user_id FROM app.project_members m JOIN app.users u ON u.id=m.user_id
     WHERE m.project_id=? AND m.role IN ('Owner','Admin') AND u.email=? FOR SHARE OF m`, pid, target)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return conflict
				}
			}
			if report.Reviewer == target {
				return nil
			}
			report.Reviewer = target
			report.Assignments = append(report.Assignments, project.Assignment{By: c.GetString("email"), To: target, At: time.Now().UTC()})
			report.Version++
			group.Version++
			return Save(tx, report)
		})
		if c.IsAborted() {
			return
		}
		switch err {
		case conflict:
			httpapi.Fail(c, 409, "CHANGED", err.Error())
		case gorm.ErrRecordNotFound:
			httpapi.Fail(c, 404, "NOT_FOUND", "报告或执行组不可见")
		default:
			if !httpapi.DatabaseError(c, err) {
				c.JSON(200, report)
			}
		}
	}
}
