package analysis

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
)

// 角色校验和写入在同一事务内完成。成员被移除时读取到的空角色也不能提交。
func lockMember(tx *gorm.DB, ctx *gin.Context, decision bool) error {
	var role string
	if err := tx.Raw("SELECT role FROM app.project_members WHERE project_id=? AND user_id=? FOR SHARE", project.Current(tx), ctx.GetString("userID")).Scan(&role).Error; err != nil {
		return err
	}
	if !permission.CanApprove(role) && (decision || role != "Member") {
		httpapi.Fail(ctx, 403, "FORBIDDEN", "当前角色无权执行此操作")
	}
	return nil
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
	registerRecheck(api, db)
	api.PUT("/analyses/:report/groups/:group/reviewer", assignReviewer(db))
	api.POST("/analyses/batch", batchDrafts(db))
	api.POST("/analyses/:report/peers", peerReview(db))
	api.POST("/analyses/:report/revalidate", revalidate(db))
	api.GET("/analyses/:report/revisions", revisionHistory(db))
	api.POST("/requirements/:id/analyses", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			ExpectedVersion     int
			ProposedDescription string
			RetireReason        string
		}](ctx)
		if !ok {
			return
		}
		report := &project.Report{Requirement: ctx.Param("id"), Base: input.ExpectedVersion, Version: 1, Status: "QUEUED", Proposal: input.ProposedDescription, Findings: []project.Finding{}, Groups: []project.Group{}}
		err := db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := lockMember(tx, ctx, false); err != nil || ctx.IsAborted() {
				return err
			}
			var card requirement.Requirement
			result := tx.Raw("SELECT version,status,description FROM app.requirements WHERE project_id=? AND code=? FOR SHARE", project.Current(tx), report.Requirement).Scan(&card)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到需求")
				return nil
			}
			if report.Base != int(card.Version) {
				httpapi.Conflict(ctx, int(card.Version))
				return nil
			}
			if card.Status == "DEPRECATED" {
				httpapi.Fail(ctx, 409, "DEPRECATED", "需求已废弃，仅可查看历史版本")
				return nil
			}
			if input.RetireReason != "" {
				if card.Status != "CONFIRMED" || report.Proposal != "" || !httpapi.Valid(input.RetireReason, 500) {
					httpapi.Fail(ctx, 400, "INVALID", "仅正式需求可提出废弃，请填写 500 字内的理由并保留原文")
					return nil
				}
				report.RetireReason = input.RetireReason
				report.Proposal = card.Description
			} else if !httpapi.Valid(report.Proposal, 12000) || (card.Status == "DRAFT" && report.Proposal != card.Description) || (card.Status == "CONFIRMED" && report.Proposal == card.Description) {
				httpapi.Fail(ctx, 400, "INVALID", "草稿需先保存再提交，正式需求请填写新的描述")
				return nil
			}
			return create(tx, report, ctx.GetString("email"))
		})
		if !ctx.IsAborted() && !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(202, gin.H{"analysisId": report.ID, "status": report.Status})
		}
	})
	api.GET("/analyses/:report", func(ctx *gin.Context) {
		report, err := Find(db.WithContext(ctx.Request.Context()), ctx.Param("report"), false)
		if err == gorm.ErrRecordNotFound {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "分析不存在")
			return
		}
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, report)
		}
	})
	api.POST("/analyses/:report/answers", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			ExpectedVersion    int
			QuestionID, Answer string
		}](ctx)
		if !ok {
			return
		}
		if !httpapi.Valid(input.Answer, 2000) || !httpapi.Valid(input.QuestionID, 100) {
			httpapi.Fail(ctx, 400, "INVALID", "请填写问题及处理意见")
			return
		}
		var status string
		err := db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
			var revision int64
			if err := tx.Raw("SELECT knowledge_revision FROM app.projects WHERE id=? FOR SHARE", project.Current(tx)).Scan(&revision).Error; err != nil {
				return err
			}
			if err := lockMember(tx, ctx, true); err != nil || ctx.IsAborted() {
				return err
			}
			report, err := Find(tx, ctx.Param("report"), true)
			if err != nil {
				return err
			}
			if report.Version != input.ExpectedVersion || report.Status != "WAITING" {
				httpapi.Conflict(ctx, report.Version)
				return nil
			}
			cards, err := requirement.Cards(tx)
			if err != nil {
				return err
			}
			if max(report.KnowledgeRevision, report.CheckedRevision) != revision || !InputsCurrent(report, cards) {
				status = "STALE"
				report.Status = status
				for i := range report.Groups {
					report.Groups[i].Status = status
				}
				return Save(tx, report)
			}
			if !Answer(report, input.QuestionID, input.Answer, ctx.GetString("email")) {
				httpapi.Fail(ctx, 400, "INVALID", "请核对待处理的问题与答复")
				return nil
			}
			status = report.Status
			return Save(tx, report)
		})
		if err == gorm.ErrRecordNotFound {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "分析不存在")
			return
		}
		if !ctx.IsAborted() && !httpapi.DatabaseError(ctx, err) {
			if status == "STALE" {
				httpapi.Fail(ctx, 409, "PLAN_STALE", "答复依据已变化，请先复核报告")
				return
			}
			ctx.JSON(202, gin.H{"analysisId": ctx.Param("report"), "status": status})
		}
	})
}
