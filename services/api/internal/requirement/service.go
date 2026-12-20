package requirement

import (
	"github.com/gin-gonic/gin"
	"strings"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func Draft(ctx *gin.Context, data *project.Project) project.Card {
	input, ok := httpapi.Bind[struct {
		ExpectedVersion    int
		Title, Description *string
		AcceptanceCriteria []string
	}](ctx)
	if !ok {
		return project.Card{}
	}
	id := ctx.Param("id")
	card := data.Cards[id]
	if id == "" {
		card = project.Card{ID: ctx.GetString("draftCode"), Status: "DRAFT", Criteria: []string{}}
		ctx.Status(201)
	} else {
		if card.Status != "DRAFT" {
			httpapi.Fail(ctx, 409, "CHANGE_REQUIRED", "正式需求需提出变更")
			return project.Card{}
		}
		// 乐观锁。两个标签页都打开 v1，第一个保存为 v2 后，第二个仍携带 v1，会收到 409。
		if input.ExpectedVersion != card.Version {
			httpapi.Conflict(ctx, card.Version)
			return project.Card{}
		}

	}
	// PATCH 只更新提交的字段。指针为 nil 代表未提供，空字符串则会进入下面的校验。
	if input.Title != nil {
		card.Title = strings.TrimSpace(*input.Title)
	}
	if input.Description != nil {
		card.Description = strings.TrimSpace(*input.Description)
	}
	if input.AcceptanceCriteria != nil {
		card.Criteria = input.AcceptanceCriteria
	}
	if !httpapi.Valid(card.Title, 160) || !httpapi.Valid(card.Description, 12000) || (id != "" && input.Title == nil && input.Description == nil && input.AcceptanceCriteria == nil) {
		httpapi.Fail(ctx, 400, "INVALID", "请填写标题和描述并检查长度")
		return project.Card{}
	}
	for _, criterion := range card.Criteria {
		if !httpapi.Valid(criterion, 12000) {
			httpapi.Fail(ctx, 400, "INVALID", "请检查验收标准")
			return project.Card{}
		}
	}
	card.Version++
	data.Cards[card.ID] = card
	return card
}
