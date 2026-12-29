package workspace

import (
	"errors"
	"gorm.io/gorm"
	"time"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

var ErrBudget = errors.New("本月付费额度不足或未设置预算")
var ErrReservation = errors.New("请求编号、预留金额或结算状态不匹配")

type Reservation struct {
	Report                        string
	Attempt                       int
	RequestID, Task, Model, Payer string
	Provider                      string
	CeilingMicros                 int64
}

// 只有首次成功预留才可发起调用。没有明确结果的请求保留占用，避免超时重试重复支付。
func Reserve(db *gorm.DB, r Reservation) (bool, error) {
	if !httpapi.Valid(r.RequestID, 128) || !httpapi.Valid(r.Model, 128) || !httpapi.Valid(r.Payer, 64) || r.CeilingMicros <= 0 {
		return false, ErrReservation
	}
	pid := project.Current(db)
	now := time.Now().UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	created := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var limit int64
		if err := tx.Raw("SELECT limit_cents::bigint*10000 FROM app.monthly_budgets WHERE project_id=? AND month=? FOR UPDATE", pid, month.Format(time.DateOnly)).Scan(&limit).Error; err != nil {
			return err
		}
		var prior Reservation
		if err := tx.Raw("SELECT request_id,task,model,payer,provider,ceiling_micros,'A-'||analysis_id AS report,attempt FROM app.model_reservations WHERE project_id=? AND request_id=?", pid, r.RequestID).Scan(&prior).Error; err != nil {
			return err
		}
		if prior.RequestID != "" {
			if prior != r {
				return ErrReservation
			}
			return nil
		}
		// 个人密钥仍需单独取得持有人的授权，项目预算不能代付。
		if r.Payer != "PROJECT" {
			return ErrPolicy
		}
		var policy struct {
			Version int64
			Allowed bool
		}
		result := tx.Raw(`SELECT w.policy_version AS version,
			w.personal_owner IS NOT NULL OR jsonb_exists(w.model_providers,?) AS allowed
			FROM app.projects p JOIN app.workspaces w ON w.id=p.workspace_id WHERE p.id=? FOR SHARE OF w`, r.Provider, pid).Scan(&policy)
		if result.Error != nil {
			return result.Error
		}
		if !policy.Allowed {
			return ErrPolicy
		}
		var committed int64
		if err := tx.Raw(`SELECT
 coalesce((SELECT sum(cost_micros) FROM app.model_usage WHERE project_id=? AND created_at>=? AND created_at<?),0)+
 coalesce((SELECT sum(ceiling_micros) FROM app.model_reservations WHERE project_id=? AND month=? AND state='HELD'),0)`,
			pid, month, month.AddDate(0, 1, 0), pid, month.Format(time.DateOnly)).Scan(&committed).Error; err != nil {
			return err
		}
		if limit-committed < r.CeilingMicros {
			return ErrBudget
		}
		created = true
		return tx.Exec(`INSERT INTO app.model_reservations(project_id,month,request_id,task,model,payer,ceiling_micros,created_at,provider,policy_version,analysis_id,attempt)
 VALUES(?,?,?,?,?,?,?,?,?,?,nullif(substr(?::text,3),'')::bigint,nullif(?,0))`, pid, month.Format(time.DateOnly), r.RequestID, r.Task, r.Model, r.Payer, r.CeilingMicros, now, r.Provider, policy.Version, r.Report, r.Attempt).Error
	})
	return created && err == nil, err
}

// nil 仅用于确认没有发出调用的请求。已发出的零费用请求仍要计一条调用记录。
type Charge struct {
	CostMicros, DurationMS int64
	Outcome                string
}

func Settle(db *gorm.DB, key string, charge *Charge) error {
	pid := project.Current(db)
	return db.Transaction(func(tx *gorm.DB) error {
		var row struct {
			State         string
			CeilingMicros int64
			UsageID       int64
		}
		if err := tx.Raw(`SELECT r.state,r.ceiling_micros,r.usage_id
 FROM app.model_reservations r
 WHERE r.project_id=? AND r.request_id=? FOR UPDATE OF r`, pid, key).Scan(&row).Error; err != nil {
			return err
		}
		if row.State != "HELD" {
			if row.State == "SETTLED" && charge != nil {
				var prior Charge
				if err := tx.Raw("SELECT cost_micros,duration_ms,outcome FROM app.model_usage WHERE project_id=? AND id=?", pid, row.UsageID).Scan(&prior).Error; err != nil {
					return err
				}
				if prior == *charge {
					return nil
				}
			}
			if row.State == "RELEASED" && charge == nil {
				return nil
			}
			return ErrReservation
		}
		if charge == nil {
			return tx.Exec("UPDATE app.model_reservations SET state='RELEASED' WHERE project_id=? AND request_id=?", pid, key).Error
		}
		if charge.CostMicros < 0 || charge.CostMicros > row.CeilingMicros || charge.DurationMS < 0 {
			return ErrReservation
		}
		return tx.Exec(`WITH recorded AS (
 INSERT INTO app.model_usage(project_id,task,model,payer,cost_micros,duration_ms,outcome,created_at,analysis_id,attempt)
 SELECT project_id,task,model,payer,?,?,?,created_at,analysis_id,attempt FROM app.model_reservations
 WHERE project_id=? AND request_id=? RETURNING id
 ) UPDATE app.model_reservations SET state='SETTLED',usage_id=recorded.id FROM recorded
 WHERE project_id=? AND request_id=?`, charge.CostMicros, charge.DurationMS, charge.Outcome, pid, key, pid, key).Error
	})
}
