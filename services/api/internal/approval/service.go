package approval

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"time"
	"traceplan/api/internal/analysis"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
)

var ErrBlocked = errors.New("group blocked")
var ErrKey = errors.New("idempotency key reused")
var ErrPermission = errors.New("approval permission revoked")

func Publish(tx *gorm.DB, id, key string, version int, userID string) (json.RawMessage, error) {
	// 同一个项目串行发布。网络断开重试时，用相同的请求编号读取第一次保存的回执。
	if err := tx.Exec("SELECT id FROM app.projects WHERE id=? FOR UPDATE", project.ID).Error; err != nil {
		return nil, err
	}
	// 在事务里锁住成员行，直到发布完成。前端看到审批按钮后，角色仍有可能发生变化。
	var actor struct{ Role, Email string }
	if err := tx.Raw("SELECT m.role,u.email FROM app.project_members m JOIN app.users u ON u.id=m.user_id WHERE m.project_id=? AND m.user_id=? FOR SHARE OF m", project.ID, userID).Scan(&actor).Error; err != nil {
		return nil, err
	}
	if !permission.CanApprove(actor.Role) {
		return nil, ErrPermission
	}
	var previous struct {
		Report       string
		GroupVersion int
		Receipt      string
	}
	result := tx.Raw("SELECT 'A-'||analysis_id::text AS report,group_version,receipt::text FROM app.approvals WHERE project_id=? AND request_key=?", project.ID, key).Scan(&previous)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		if previous.Report != id || version != previous.GroupVersion {
			return nil, ErrKey
		}
		return json.RawMessage(previous.Receipt), nil
	}
	report, err := analysis.Find(tx, id, true)
	if err != nil {
		return nil, err
	}
	if len(report.Groups) == 0 {
		return nil, ErrBlocked
	}
	group := &report.Groups[0]
	if group.Status == "STALE" || group.Version != version {
		return nil, requirement.ErrConflict
	}
	if group.Status != "READY" || len(group.Blocked) > 0 {
		return nil, ErrBlocked
	}
	cards, err := requirement.Cards(tx)
	if err != nil {
		return nil, err
	}
	versions := map[string]int{}
	for _, finding := range report.Findings {
		source := cards[finding.Source]
		if source.Version != finding.Version || source.Description != finding.Quote {
			return nil, requirement.ErrConflict
		}
	}
	// 只信任服务端存下的差异。任何一项已变更，整个事务回滚，前面写入的快照也会撤销。
	for _, change := range group.Changes {
		card := cards[change.ID]
		if card.Version != change.Base || card.Description != change.Before {
			return nil, requirement.ErrConflict
		}
		card.Description = change.After
		card.Version++
		if err := requirement.Save(tx, card); err != nil {
			return nil, err
		}
		if err := tx.Exec("INSERT INTO app.tasks(project_id,code,status,title,source_version) VALUES (?,?,'待处理',?,?)", project.ID, change.ID, card.Title, card.Version).Error; err != nil {
			return nil, err
		}
		versions[card.ID] = card.Version
	}
	report.Approved = time.Now().UTC().Format(time.RFC3339)
	report.ApprovedBy = actor.Email
	report.Status = "APPLIED"
	report.Version++
	group.Status = "APPLIED"
	if err := analysis.Save(tx, report); err != nil {
		return nil, err
	}
	receipt, err := json.Marshal(map[string]any{"receiptId": "R-" + id, "status": "APPLIED", "groupId": group.ID, "appliedVersions": versions})
	if err != nil {
		return nil, err
	}
	err = tx.Exec("INSERT INTO app.approvals SELECT project_id,id,?,?,?::jsonb FROM app.analyses WHERE project_id=? AND 'A-'||id::text=?", key, version, string(receipt), project.ID, id).Error
	if err != nil {
		return nil, err
	}
	// 本地示例中的其他报告都基于同一条邀请规则，发布后旧预览需要重新分析。
	err = tx.Exec(`UPDATE app.analyses SET report=jsonb_set(jsonb_set(report,'{status}','"STALE"'),'{groups,0,status}','"STALE"') WHERE project_id=? AND report->>'status' IN ('WAITING','READY')`, project.ID).Error
	return receipt, err
}
