package document

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
)

type selection struct {
	Action string `json:"action"`
	Text   string `json:"text"`
}

type suggestion struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Criteria    []string `json:"acceptanceCriteria"`
}

// 选区可以来自未保存的新文档。只统计调用，不保存原文，也不允许 Python 直接发起审批。
func previewSelection(ctx *gin.Context, db *gorm.DB) {
	input, ok := httpapi.Bind[selection](ctx)
	if !ok {
		return
	}
	if !httpapi.Valid(input.Text, 4000) || (input.Action != "polish" && input.Action != "extract" && input.Action != "propose") {
		httpapi.Fail(ctx, 400, "INVALID_SELECTION", "请选择 1 到 4000 字的正文和有效操作")
		return
	}
	var result suggestion
	err := aiclient.Post(db, "selection", input, &result)
	if err != nil || !httpapi.Valid(result.Description, 12000) || (input.Action == "extract" && !httpapi.Valid(result.Title, 160)) || result.Criteria == nil {
		httpapi.Fail(ctx, http.StatusBadGateway, "SUGGESTION_UNAVAILABLE", "无法生成建议，请检查本机 AI 服务后重试")
		return
	}
	for _, criterion := range result.Criteria {
		if !httpapi.Valid(criterion, 12000) {
			httpapi.Fail(ctx, http.StatusBadGateway, "INVALID_SUGGESTION", "建议中的验收标准无效")
			return
		}
	}
	ctx.JSON(http.StatusOK, result)
}
