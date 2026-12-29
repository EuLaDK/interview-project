package workspace

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type monthlyBudget struct {
	Holds           []heldCall `json:"holds,omitempty" gorm:"-"`
	ReservedMicros  int64      `json:"reservedMicros"`
	Version         int64      `json:"version"`
	LimitCents      int64      `json:"limitCents"`
	WarnPercent     int64      `json:"warnPercent"`
	RemainingMicros int64      `json:"remainingMicros"`
	State           string     `json:"state"`
}

type heldCall struct {
	Provider      string    `json:"provider,omitempty"`
	PolicyVersion int64     `json:"policyVersion,omitempty"`
	RequestID     string    `json:"requestId"`
	Task          string    `json:"task"`
	Model         string    `json:"model"`
	Payer         string    `json:"payer"`
	CeilingMicros int64     `json:"ceilingMicros"`
	CreatedAt     time.Time `json:"createdAt"`
}

func (budget *monthlyBudget) calculate(items []usageRow) {
	if budget.Version == 0 {
		budget.State = "UNSET"
		return
	}
	// 1 分等于 10000 微元。先按原始精度合计，避免多次小额请求逐笔取整后丢失费用。
	limit := budget.LimitCents * 10000
	spent := budget.ReservedMicros
	for _, item := range items {
		spent += item.CostMicros
	}
	budget.RemainingMicros = max(0, limit-spent)
	switch {
	case spent >= limit:
		budget.State = "EXHAUSTED"
	case spent >= limit*budget.WarnPercent/100:
		budget.State = "WARNING"
	default:
		budget.State = "NORMAL"
	}
}

func SaveBudget(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.GetString("role") != "Owner" {
			httpapi.Fail(ctx, 403, "FORBIDDEN", "仅项目负责人可设置预算")
			return
		}
		input, ok := httpapi.Bind[struct {
			Month                       string
			LimitCents, ExpectedVersion *int64
			WarnPercent                 int
		}](ctx)
		if !ok {
			return
		}
		start, err := time.Parse("2006-01", input.Month)
		if err != nil || start.Year() < 1 || input.LimitCents == nil || *input.LimitCents < 0 || *input.LimitCents > 2147483647 || input.WarnPercent < 1 || input.WarnPercent > 100 || input.ExpectedVersion == nil || *input.ExpectedVersion < 0 {
			httpapi.Fail(ctx, 400, "INVALID", "请核对月份、预算金额、预警比例及版本")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		// 创建时只接受版本 0。后续修改使用条件更新，旧页面不能覆盖已经保存的新预算。
		var version int64
		result := conn.Raw(`WITH owner AS (
            SELECT project_id,user_id FROM app.project_members WHERE project_id=? AND user_id=? AND role='Owner' FOR SHARE
        ), saved AS (
            INSERT INTO app.monthly_budgets(project_id,month,updated_by,limit_cents,warn_percent,version)
            SELECT project_id,?::date,user_id,?,?,1 FROM owner WHERE ?::bigint=0
            ON CONFLICT DO NOTHING RETURNING version
        ), changed AS (
            UPDATE app.monthly_budgets b SET limit_cents=?,warn_percent=?,updated_by=o.user_id,updated_at=now(),version=b.version+1
            FROM owner o WHERE b.project_id=o.project_id AND b.month=?::date AND b.version=? RETURNING b.version
        ) SELECT version FROM saved UNION ALL SELECT version FROM changed`, project.Current(conn), ctx.GetString("userID"),
			input.Month+"-01", *input.LimitCents, input.WarnPercent, *input.ExpectedVersion,
			*input.LimitCents, input.WarnPercent, input.Month+"-01", *input.ExpectedVersion).Scan(&version)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(ctx, 409, "BUDGET_CHANGED", "预算或项目权限已变更，请重新核对")
			return
		}
		ctx.JSON(200, gin.H{"version": version})
	}
}
