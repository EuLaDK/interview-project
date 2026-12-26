package approval

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"time"
	"traceplan/api/internal/analysis"
	"traceplan/api/internal/knowledge"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
)

var ErrBlocked = errors.New("group blocked")
var ErrKey = errors.New("idempotency key reused")
var ErrPermission = errors.New("approval permission revoked")

func Decide(tx *gorm.DB, id, key string, version int, userID, reason string) (json.RawMessage, error) {
	// 同一个项目串行发布。网络断开重试时，用相同的请求编号读取第一次保存的回执。
	var revision int64
	if err := tx.Raw("SELECT knowledge_revision FROM app.projects WHERE id=? FOR UPDATE", project.Current(tx)).Scan(&revision).Error; err != nil {
		return nil, err
	}
	// 在事务里锁住成员行，直到发布完成。前端看到审批按钮后，角色仍有可能发生变化。
	var actor struct{ Role, Email string }
	if err := tx.Raw("SELECT m.role,u.email FROM app.project_members m JOIN app.users u ON u.id=m.user_id WHERE m.project_id=? AND m.user_id=? FOR SHARE OF m", project.Current(tx), userID).Scan(&actor).Error; err != nil {
		return nil, err
	}
	if !permission.CanApprove(actor.Role) {
		return nil, ErrPermission
	}
	var previous struct {
		Report       string
		GroupVersion int
		Receipt      string
		Reason       string
		Actor        string
	}
	result := tx.Raw("SELECT 'A-'||analysis_id::text AS report,group_version,receipt::text,receipt->>'reason' AS reason,receipt->>'actor' AS actor FROM app.approvals WHERE project_id=? AND request_key=?", project.Current(tx), key).Scan(&previous)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		if previous.Report != id || version != previous.GroupVersion || previous.Reason != reason || (previous.Actor != "" && previous.Actor != userID) {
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
	if group.Status == "STALE" || group.Version != version || report.KnowledgeRevision != revision {
		return nil, requirement.ErrConflict
	}
	// 退回只归档决定与原始差异。保留原报告，重新送审时从当前需求创建另一份报告。
	if reason != "" {
		if report.Status != "READY" && report.Status != "WAITING" {
			return nil, ErrBlocked
		}
		report.ReturnedAt, report.ReturnedBy, report.ReturnReason = time.Now().UTC().Format(time.RFC3339), actor.Email, reason
		return archive(tx, report, key, userID, "REJECTED", nil)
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
		if err := requirement.Publish(tx, card); err != nil {
			return nil, err
		}
		if err := tx.Exec("INSERT INTO app.tasks(project_id,code,status,title,source_version) VALUES (?,?,'待处理',?,?)", project.Current(tx), change.ID, card.Title, card.Version).Error; err != nil {
			return nil, err
		}
		versions[card.ID] = card.Version
	}
	if err := knowledge.Refresh(tx, *report); err != nil {
		return nil, err
	}
	report.Approved = time.Now().UTC().Format(time.RFC3339)
	report.ApprovedBy = actor.Email
	return archive(tx, report, key, userID, "APPLIED", versions)
}

func archive(tx *gorm.DB, report *project.Report, key, userID, status string, versions map[string]int) (json.RawMessage, error) {
	group := &report.Groups[0]
	report.Status = status
	report.Version++
	group.Status = status
	if err := analysis.Save(tx, report); err != nil {
		return nil, err
	}
	receipt, err := json.Marshal(map[string]any{"receiptId": "R-" + report.ID, "status": status, "groupId": group.ID, "appliedVersions": versions, "actor": userID, "reason": report.ReturnReason})
	if err != nil {
		return nil, err
	}
	err = tx.Exec("INSERT INTO app.approvals SELECT project_id,id,?,?,?::jsonb FROM app.analyses WHERE project_id=? AND 'A-'||id::text=?", key, group.Version, string(receipt), project.Current(tx), report.ID).Error
	if err != nil {
		return nil, err
	}
	// 演示版保守地复核同一项目的旧报告。只检查原引用会漏掉新加入的冲突来源。
	if status == "REJECTED" {
		return receipt, nil
	}
	if err := tx.Exec("UPDATE app.projects SET knowledge_revision=knowledge_revision+1 WHERE id=?", project.Current(tx)).Error; err != nil {
		return nil, err
	}
	err = tx.Exec(`UPDATE app.analyses SET report=jsonb_set(jsonb_set(report,'{status}','"STALE"'),'{groups,0,status}','"STALE"')
        WHERE project_id=? AND report->>'status' IN ('WAITING','READY')`, project.Current(tx)).Error
	return receipt, err
}
