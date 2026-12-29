package workspace

import (
	"database/sql"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type callRow struct {
	Provider      string    `json:"provider,omitempty"`
	PolicyVersion int64     `json:"policyVersion,omitempty"`
	ID            int64     `json:"id"`
	CreatedAt     time.Time `json:"createdAt"`
	Report        string    `json:"report,omitempty"`
	Attempt       int       `json:"attempt,omitempty"`
	Task          string    `json:"task"`
	Model         string    `json:"model"`
	Payer         string    `json:"payer"`
	Outcome       string    `json:"outcome"`
	DurationMS    int64     `json:"durationMs"`
	CostMicros    int64     `json:"costMicros"`
}

func ModelCalls(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != "Owner" {
			httpapi.Fail(c, 403, "FORBIDDEN", "仅项目负责人可查看调用记录")
			return
		}
		start, err := time.Parse("2006-01", c.Query("month"))
		before, e := strconv.ParseInt(c.DefaultQuery("before", "9223372036854775807"), 10, 64)
		if err != nil || start.Year() < 1 || e != nil || before < 1 {
			httpapi.Fail(c, 400, "INVALID", "请核对账期和分页编号")
			return
		}
		conn := db.WithContext(c.Request.Context())
		query := conn.Table("app.model_usage AS u").
			Joins("LEFT JOIN app.model_reservations r ON r.usage_id=u.id AND r.project_id=u.project_id").
			Select("u.id,u.created_at,'A-'||u.analysis_id AS report,u.attempt,u.task,u.model,u.payer,u.outcome,u.duration_ms,u.cost_micros,r.provider,r.policy_version").
			Where("u.project_id=? AND u.created_at>=? AND u.created_at<? AND u.id<?", project.Current(conn), start, start.AddDate(0, 1, 0), before)
		if c.Query("failed") == "true" {
			query = query.Where("outcome<>'OK'")
		}
		switch task := c.Query("task"); task {
		case "":
		case "analyze", "search", "selection", "index", "planning", "interview/guide", "acceptance/summary":
			query = query.Where("u.task=?", task)
		default:
			httpapi.Fail(c, 400, "INVALID", "请选择有效的任务类型")
			return
		}
		switch outcome := c.Query("outcome"); outcome {
		case "":
		case "OK", "TIMEOUT", "CANCELLED", "UNAVAILABLE", "REJECTED", "INVALID_RESPONSE":
			if outcome == "OK" && c.Query("failed") == "true" {
				httpapi.Fail(c, 400, "INVALID", "调用结果条件冲突")
				return
			}
			query = query.Where("u.outcome=?", outcome)
		default:
			httpapi.Fail(c, 400, "INVALID", "请选择有效的调用结果")
			return
		}
		if report := c.Query("report"); report != "" {
			query = query.Where("'A-'||u.analysis_id=?", report)
		}
		items := []callRow{}
		if httpapi.DatabaseError(c, query.Order("id DESC").Limit(26).Scan(&items).Error) {
			return
		}
		var next int64
		if len(items) > 25 {
			next = items[24].ID
			items = items[:25]
		}
		c.JSON(200, gin.H{"items": items, "nextBefore": next})
	}
}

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
		var budget monthlyBudget
		// 结算会在同一事务中释放占用和记账。两次查询必须读取同一快照。
		err = conn.Transaction(func(tx *gorm.DB) error {
			err := tx.Raw(`SELECT task,model,payer,outcome,count(*) AS calls,sum(duration_ms)::bigint AS duration_ms,
            sum(cost_micros)::bigint AS cost_micros FROM app.model_usage
            WHERE project_id=? AND created_at>=? AND created_at<? GROUP BY task,model,payer,outcome
            ORDER BY task,model,payer,outcome`, project.Current(conn), start, start.AddDate(0, 1, 0)).Scan(&items).Error
			if err != nil {
				return err
			}
			if err := tx.Raw(`SELECT limit_cents,warn_percent,version,coalesce((SELECT sum(ceiling_micros)
		FROM app.model_reservations r WHERE r.project_id=b.project_id AND r.month=b.month AND r.state='HELD'),0) AS reserved_micros
		FROM app.monthly_budgets b WHERE project_id=? AND month=?::date`, project.Current(conn), month+"-01").Scan(&budget).Error; err != nil {
				return err
			}
			if budget.ReservedMicros == 0 {
				return nil
			}
			return tx.Raw(`SELECT request_id,task,model,payer,ceiling_micros,created_at,provider,policy_version
			 FROM app.model_reservations WHERE project_id=? AND month=?::date AND state='HELD'
			 ORDER BY created_at,request_id LIMIT 25`, project.Current(tx), month+"-01").Scan(&budget.Holds).Error
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if !httpapi.DatabaseError(ctx, err) {
			budget.calculate(items)
			ctx.JSON(200, gin.H{"month": month, "items": items, "budget": budget})
		}
	}
}
