package analysis

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
)

func propose(ctx *gin.Context, cards map[string]project.Card) *project.Report {
	input, ok := httpapi.Bind[struct {
		ExpectedVersion     int
		ProposedDescription string
	}](ctx)
	if !ok {
		return nil
	}
	card := cards[ctx.Param("id")]
	if card.ID == "" {
		httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到需求")
		return nil
	}
	if input.ExpectedVersion != card.Version {
		httpapi.Conflict(ctx, card.Version)
		return nil
	}
	if !httpapi.Valid(input.ProposedDescription, 12000) || (card.Status == "DRAFT" && input.ProposedDescription != card.Description) || (card.Status == "CONFIRMED" && input.ProposedDescription == card.Description) {
		httpapi.Fail(ctx, 400, "INVALID", "草稿需先保存再提交，正式需求请填写新的描述")
		return nil
	}
	return &project.Report{Requirement: card.ID, Base: card.Version, Version: 1, Status: "QUEUED", Proposal: input.ProposedDescription, Findings: []project.Finding{}, Groups: []project.Group{}}
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
	registerRecheck(api, db)
	api.GET("/analyses/:report/revisions", revisionHistory(db))
	api.POST("/requirements/:id/analyses", func(ctx *gin.Context) {
		conn := db.WithContext(ctx.Request.Context())
		cards, err := requirement.Cards(conn)
		if httpapi.DatabaseError(ctx, err) {
			return
		}
		// 先保存提案再返回 202。关闭浏览器不会取消已提交的任务。
		report := propose(ctx, cards)
		if report == nil {
			return
		}
		if !httpapi.DatabaseError(ctx, Create(conn, report)) {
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
			report, err := Find(tx, ctx.Param("report"), true)
			if err != nil {
				return err
			}
			if report.Version != input.ExpectedVersion || report.Status != "WAITING" {
				httpapi.Conflict(ctx, report.Version)
				return nil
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
			ctx.JSON(202, gin.H{"analysisId": ctx.Param("report"), "status": status})
		}
	})
}
