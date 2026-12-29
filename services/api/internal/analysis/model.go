package analysis

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"time"
	"traceplan/api/internal/project"
	"traceplan/api/internal/workspace"
)

// 项目付费调用只允许在明确指定的项目执行。未取得最终费用时保留预留，不自动重发。
type ProjectModel struct {
	ProjectID, Provider, Model string
	CeilingMicros              int64
	Invoke                     func(context.Context, string, string, map[string]string, bool) ([]project.Finding, *workspace.Charge, error)
}

func (m *ProjectModel) run(db *gorm.DB, r *project.Report, sources map[string]string, invitation bool) ([]project.Finding, error) {
	if m.ProjectID != project.Current(db) || m.Invoke == nil || m.Provider == "" {
		return nil, workspace.ErrPolicy
	}
	key := "analyze/" + r.ID
	created, err := workspace.Reserve(db, workspace.Reservation{RequestID: key, Task: "analyze", Provider: m.Provider, Model: m.Model, Payer: "PROJECT", CeilingMicros: m.CeilingMicros, Report: r.ID, Attempt: r.Attempts})
	if err != nil {
		if errors.Is(err, workspace.ErrBudget) || errors.Is(err, workspace.ErrPolicy) {
			return nil, err
		}
		return nil, workspace.ErrReservation
	}
	if !created {
		return nil, workspace.ErrReservation
	}
	findings, charge, callErr := m.Invoke(db.Statement.Context, r.Requirement, r.Proposal, sources, invitation)
	if charge == nil {
		return nil, workspace.ErrReservation
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(db.Statement.Context), 3*time.Second)
	defer cancel()
	if workspace.Settle(db.WithContext(ctx), key, charge) != nil {
		return nil, workspace.ErrReservation
	}
	if callErr != nil || charge.Outcome != "OK" || findings == nil {
		return nil, errors.New("模型未返回有效结果，请核对调用明细后重试")
	}
	return findings, nil
}
