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
	if card.ID != "REQ-008" || !httpapi.Valid(input.ProposedDescription, 12000) {
		httpapi.Fail(ctx, 400, "INVALID", "模拟分析只支持 REQ-008 的邀请有效期变更")
		return nil
	}
	return &project.Report{Requirement: card.ID, Base: card.Version, Version: 1, Status: "QUEUED", Proposal: input.ProposedDescription, Findings: []project.Finding{}, Groups: []project.Group{}}
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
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
		if input.QuestionID != "Q-018" || input.Answer != "每次重发时都生成新链接。" {
			httpapi.Fail(ctx, 400, "INVALID", "模拟模式只支持确认重发生成新链接")
			return
		}
		err := db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
			report, err := Find(tx, ctx.Param("report"), true)
			if err != nil {
				return err
			}
			if report.Version != input.ExpectedVersion || report.Status != "WAITING" {
				httpapi.Conflict(ctx, report.Version)
				return nil
			}
			Answer(report, input.Answer)
			return Save(tx, report)
		})
		if err == gorm.ErrRecordNotFound {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "分析不存在")
			return
		}
		if !ctx.IsAborted() && !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(202, gin.H{"analysisId": ctx.Param("report"), "status": "READY"})
		}
	})
}
