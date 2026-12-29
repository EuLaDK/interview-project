package analysis

import (
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"slices"
	"time"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
)

// 只恢复没有人工决定、差异和来源完全相同的普通报告。
// 任何原文、版本、风险理由或两跳路径变化都需要生成独立的复核报告。
func unchanged(old, fresh *project.Report) bool {
	if len(old.Groups) != 1 || len(fresh.Groups) != 1 || old.Answer != "" || old.Status != "STALE" {
		return false
	}
	a, b := old.Groups[0], fresh.Groups[0]
	return a.ID == b.ID && a.Status == "STALE" && slices.Equal(a.Changes, b.Changes) && slices.Equal(a.Blocked, b.Blocked) && slices.Equal(old.Findings, fresh.Findings)
}

var errRevalidate = errors.New("依据、版本或变更范围已变化，请按原提案重新分析")
var errUnavailable = errors.New("暂时无法核对新增来源，原报告仍为失效状态")

func revalidate(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		input, ok := httpapi.Bind[struct{ ExpectedVersion int }](c)
		if !ok {
			return
		}
		conn := db.WithContext(c.Request.Context())
		err := restoreReport(conn, c, input.ExpectedVersion)
		if c.IsAborted() {
			return
		}
		switch err {
		case gorm.ErrRecordNotFound:
			httpapi.Fail(c, 404, "NOT_FOUND", "报告不存在")
		case errRevalidate:
			httpapi.Fail(c, 409, "CHANGED", err.Error())
		case errUnavailable:
			httpapi.Fail(c, 503, "UNAVAILABLE", err.Error())
		default:
			if !httpapi.DatabaseError(c, err) {
				c.JSON(200, gin.H{"restored": true})
			}
		}
	}
}

func restoreReport(db *gorm.DB, c *gin.Context, version int) error {
	pid := project.Current(db)
	old, err := Find(db, c.Param("report"), false)
	if err != nil {
		return err
	}
	if old.Status != "STALE" || old.Version != version || len(old.Groups) != 1 || (pid == project.ID && old.Requirement == "REQ-008") {
		return errRevalidate
	}
	for _, item := range old.Findings {
		if item.Decision != "" {
			return errRevalidate
		}
	}
	var revision int64
	if err := db.Raw("SELECT knowledge_revision FROM app.projects WHERE id=?", pid).Scan(&revision).Error; err != nil {
		return err
	}
	cards, err := requirement.Cards(db)
	if err != nil {
		return err
	}
	if !InputsCurrent(old, cards) {
		return errRevalidate
	}
	fresh := &project.Report{Requirement: old.Requirement, Proposal: old.Proposal, Base: old.Base, PreviousReport: old.ID, RetireReason: old.RetireReason}
	fresh.GroupID = old.GroupID
	inputs, err := priorInputs(db, fresh)
	if err != nil {
		return err
	}
	if err := analyze(aiclient.WithReport(db, old.ID, 0), fresh, cards, false, &inputs); err != nil {
		return errUnavailable
	}
	if err := addReviewReasons(db, fresh, cards); err != nil {
		return err
	}
	if !unchanged(old, fresh) {
		return errRevalidate
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var latest int64
		if err := tx.Raw("SELECT knowledge_revision FROM app.projects WHERE id=? FOR UPDATE", pid).Scan(&latest).Error; err != nil {
			return err
		}
		if latest != revision {
			return errRevalidate
		}
		if err := lockMember(tx, c, false); err != nil || c.IsAborted() {
			return err
		}
		current, err := Find(tx, old.ID, true)
		if err != nil {
			return err
		}
		var superseded bool
		if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM app.analyses WHERE project_id=? AND report->>'previousReport'=?)", pid, old.ID).Scan(&superseded).Error; err != nil {
			return err
		}
		if superseded || current.Version != version || !unchanged(current, fresh) {
			return errRevalidate
		}
		cards, err := requirement.Cards(tx)
		if err != nil {
			return err
		}
		if !InputsCurrent(current, cards) {
			return errRevalidate
		}
		current.Version++
		current.Groups[0].Version++
		current.Status = fresh.Status
		current.Groups[0].Status = fresh.Groups[0].Status
		current.Revalidations = append(current.Revalidations, project.Revalidation{
			By: c.GetString("email"), At: time.Now().UTC().Format(time.RFC3339Nano),
			From: max(current.KnowledgeRevision, current.CheckedRevision), To: revision,
			Checked: fresh.CheckedSources, Reused: fresh.ReusedSources, Version: current.Version,
		})
		current.CheckedRevision = revision
		if err := saveInputs(tx, current.ID, inputs); err != nil {
			return err
		}
		return Save(tx, current)
	})
}
