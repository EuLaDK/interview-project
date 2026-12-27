package workspace

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type usageRow struct {
	Task       string `json:"task"`
	Model      string `json:"model"`
	Payer      string `json:"payer"`
	Outcome    string `json:"outcome"`
	Calls      int64  `json:"calls"`
	DurationMS int64  `json:"durationMs"`
	CostMicros int64  `json:"costMicros"`
}

// 与项目设置共用 Owner 权限。按 UTC 自然月汇总，左闭右开，跨月零点的调用只算一次。
func ModelUsage(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.GetString("role") != "Owner" {
			httpapi.Fail(ctx, 403, "FORBIDDEN", "仅项目负责人可查看用量")
			return
		}
		month := ctx.DefaultQuery("month", time.Now().UTC().Format("2006-01"))
		start, err := time.Parse("2006-01", month)
		if err != nil || start.Year() < 1 {
			httpapi.Fail(ctx, 400, "INVALID", "请指定有效的账期月份")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		items := []usageRow{}
		err = conn.Raw(`SELECT task,model,payer,outcome,count(*) AS calls,sum(duration_ms)::bigint AS duration_ms,
            sum(cost_micros)::bigint AS cost_micros FROM app.model_usage
            WHERE project_id=? AND created_at>=? AND created_at<? GROUP BY task,model,payer,outcome
            ORDER BY task,model,payer,outcome`, project.Current(conn), start, start.AddDate(0, 1, 0)).Scan(&items).Error
		if httpapi.DatabaseError(ctx, err) {
			return
		}
		var budget monthlyBudget
		err = conn.Raw(`SELECT limit_cents,warn_percent,version FROM app.monthly_budgets WHERE project_id=? AND month=?::date`, project.Current(conn), month+"-01").Scan(&budget).Error
		if !httpapi.DatabaseError(ctx, err) {
			budget.calculate(items)
			ctx.JSON(200, gin.H{"month": month, "items": items, "budget": budget})
		}
	}
}
