package requirement

import (
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
)

type interviewPreview struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Criterion   string `json:"criterion"`
	Decision    string `json:"decision"`
}

func validAnswers(goal, rule, test string) bool {
	return utf8.RuneCountInString(goal) <= 160 && utf8.RuneCountInString(rule) <= 12000 && utf8.RuneCountInString(test) <= 12000
}

func (preview interviewPreview) validLength() bool {
	return validAnswers(preview.Title, preview.Description, preview.Criterion) && utf8.RuneCountInString(preview.Decision) <= 12000
}

// 使用独立的输入类型。即使前端误传整份会话，私人备注也不会离开 Go 服务。
type guideInput struct {
	Goal string `json:"goal"`
	Rule string `json:"rule"`
	Test string `json:"test"`
}

type interviewGuide struct {
	Field    string            `json:"field"`
	Question string            `json:"question,omitempty"`
	Hint     string            `json:"hint,omitempty"`
	Preview  *interviewPreview `json:"preview,omitempty"`
}

func (guide interviewGuide) valid(input guideInput) bool {
	for _, answer := range []struct{ field, value string }{{"goal", input.Goal}, {"rule", input.Rule}, {"test", input.Test}} {
		if strings.TrimSpace(answer.value) == "" {
			return guide.Field == answer.field && guide.Preview == nil && httpapi.Valid(guide.Question, 300) && httpapi.Valid(guide.Hint, 1000)
		}
	}
	preview := guide.Preview
	return guide.Field == "preview" && preview != nil && preview.validLength() && httpapi.Valid(preview.Title, 160) && httpapi.Valid(preview.Description, 12000) && httpapi.Valid(preview.Criterion, 12000) && httpapi.Valid(preview.Decision, 12000)
}

func guideInterview(ctx *gin.Context, db *gorm.DB) {
	input, ok := httpapi.Bind[guideInput](ctx)
	if !ok {
		return
	}
	if !validAnswers(input.Goal, input.Rule, input.Test) {
		httpapi.Fail(ctx, 400, "INVALID", "请检查访谈内容长度")
		return
	}
	var guide interviewGuide
	// 生成建议不持有数据库锁，模拟服务暂时不可用时仍能保存、手填和发布。
	if err := aiclient.Post(db, "interview/guide", input, &guide); err != nil || !guide.valid(input) {
		httpapi.Fail(ctx, 502, "GUIDE_UNAVAILABLE", "访谈建议暂时不可用，可继续手动填写")
		return
	}
	ctx.JSON(200, guide)
}
