package analysis

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"log"
	"strings"
	"time"
	"traceplan/api/internal/knowledge"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
	"traceplan/api/internal/workspace"
)

func analyze(db *gorm.DB, report *project.Report, cards map[string]project.Card, demo bool, inputs *ruleInputs) error {
	return analyzeUsing(db, report, cards, demo, inputs, nil)
}

func analyzeUsing(db *gorm.DB, report *project.Report, cards map[string]project.Card, demo bool, inputs *ruleInputs, model *ProjectModel) error {
	card := cards[report.Requirement]
	sources := map[string]string{}
	for id, item := range cards {
		if item.Status == "CONFIRMED" && id != card.ID {
			sources[id] = item.Description
		}
	}
	invitation := demo && card.ID == "REQ-008"
	if report.RetireReason != "" {
		if card.Status != "CONFIRMED" || card.Description != report.Proposal {
			return errors.New("废弃目标已变化")
		}
		links := referenceReasons(card, "", sources)
		group := project.Group{ID: "G-1", Version: 1, Status: "READY", Blocked: []string{}, Changes: []project.Change{{ID: card.ID, Base: card.Version, Before: card.Description, After: card.Description}}}
		report.CheckedSources = len(sources)
		prepare(report, group, mergeReferences([]project.Finding{}, links, cards))
		return nil
	}
	var findings []project.Finding
	var err error
	if model != nil {
		// 付费模型使用完整上下文，不能沿用或生成本地逐来源缓存。
		*inputs = ruleInputs{}
		findings, err = model.run(db, report, sources, invitation)
		report.CheckedSources = len(sources)
	} else if invitation {
		// 邀请模板会联合修改多个来源，不能使用逐来源缓存。
		findings, err = aiclient.Analyze(db, report.Proposal, sources, card.ID, true)
		report.CheckedSources = len(sources)
	} else {
		findings, err = ordinaryFindings(db, report, cards, sources, inputs)
	}
	if err != nil {
		return err
	}
	group := project.Group{ID: "G-1", Version: 1, Status: "READY", Blocked: []string{}, Changes: []project.Change{{ID: card.ID, Base: card.Version, Before: card.Description, After: report.Proposal}}}
	if !invitation {
		links := referenceReasons(card, report.Proposal, sources)
		// 普通提案只允许改目标本身。即使模拟服务返回了其他修改，也不能进入执行组。
		for index := range findings {
			item := &findings[index]
			quote, ok := sources[item.Source]
			if !ok || item.Quote != quote || !httpapi.Valid(item.Reason, 1000) {
				return errors.New("引用与项目原文不符")
			}
			// 服务端自行生成问题编号。AI 无权提供审批人、处理意见或可执行修改。
			item.Question, item.Decision, item.Reviewer, item.After = "", "", "", ""
			switch item.Kind {
			case "REFERENCE":
				if !strings.Contains(quote, "["+card.ID+"]") && !strings.Contains(report.Proposal, "["+item.Source+"]") {
					return errors.New("原文中缺少显式引用")
				}
			case "CONFLICT", "UNCERTAIN":
				item.Question = "review-" + item.Source
				group.Blocked = append(group.Blocked, item.Question)
			default:
				return errors.New("未知的分析结论")
			}
			item.Version = cards[item.Source].Version
			delete(sources, item.Source)
		}
		prepare(report, group, mergeReferences(findings, links, cards))
		return nil
	}
	// 模拟场景有三条已知关联。每核对一条就从表中删除，防止重复引用冒充完整结果。
	kinds := map[string]string{"REQ-012": "CONFLICT", "REQ-015": "CONFLICT", "REQ-018": "UNCERTAIN"}
	for _, code := range []string{"REQ-015", "REQ-018"} {
		if strings.Contains(cards[code].Description, "新链接") {
			kinds[code] = "CLARIFIED"
		}
	}
	for index := range findings {
		item := &findings[index]
		source := cards[item.Source]
		item.Question, item.Decision, item.Reviewer = "", "", ""
		if kinds[item.Source] == "" || item.Kind != kinds[item.Source] || item.Quote != source.Description || !httpapi.Valid(item.After, 12000) || !httpapi.Valid(item.Reason, 12000) {
			return errors.New("分析引用与原文不符")
		}
		delete(kinds, item.Source)
		item.Version = source.Version
		// 已确认的换链规则保留为依据，不创建内容完全相同的新修订版。
		if item.Kind == "CLARIFIED" {
			continue
		}
		if item.Kind == "UNCERTAIN" {
			item.Question = "Q-018"
			group.Blocked = append(group.Blocked, item.Question)
		}
		group.Changes = append(group.Changes, project.Change{ID: source.ID, Base: source.Version, Before: source.Description, After: item.After})
	}
	prepare(report, group, findings)
	return nil
}

func prepare(report *project.Report, group project.Group, findings []project.Finding) {
	if report.GroupID != "" {
		group.ID = report.GroupID
	}
	report.Findings = findings
	report.Status = "READY"
	if len(group.Blocked) > 0 {
		report.Status = "WAITING"
		group.Status = "BLOCKED"
	}
	report.Groups = []project.Group{group}
}

func retryFailure(report *project.Report, err error, now time.Time) {
	report.Error = err.Error()
	report.RetryAt = nil
	report.Status = "FAILED"
	report.PauseReason = ""
	switch {
	case errors.Is(err, workspace.ErrBudget):
		report.Status, report.PauseReason, report.Error = "PAUSED", "BUDGET", workspace.ErrBudget.Error()
		return
	case errors.Is(err, workspace.ErrPolicy):
		report.Status, report.PauseReason, report.Error = "PAUSED", "POLICY", workspace.ErrPolicy.Error()
		return
	case errors.Is(err, workspace.ErrReservation):
		report.Status, report.PauseReason, report.Error = "PAUSED", "BILLING", "调用结算状态待核对"
		return
	}
	if !errors.Is(err, aiclient.ErrUnavailable) {
		return
	}
	if report.Attempts >= 3 {
		report.PauseReason = "RETRY_LIMIT"
		report.Status = "PAUSED"
		return
	}
	delay := 5 * time.Second
	if report.Attempts == 2 {
		delay = 20 * time.Second
	}
	next := now.Add(delay)
	report.RetryAt = &next
	report.Status = "QUEUED"
}

// 领取和写回各使用一次短事务。调用 Python 期间不持有数据库锁。
func ProcessNext(db *gorm.DB) (bool, error) {
	return ProcessNextWithModel(db, nil)
}

func ProcessNextWithModel(db *gorm.DB, model *ProjectModel) (bool, error) {
	var job struct {
		ID, Project string
		ClaimedAt   time.Time
	}
	var scope *string
	if model != nil {
		scope = &model.ProjectID
	}
	result := db.Raw(`WITH next AS (
   SELECT id,project_id FROM app.analyses WHERE (?::uuid IS NULL OR project_id=?::uuid) AND ((report->>'status'='QUEUED' AND
     coalesce((report->>'retryAt')::timestamptz,'-infinity')<=clock_timestamp()) OR
     (report->>'status'='RUNNING' AND claimed_at < now()-interval '30 seconds'))
   ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED
 ) UPDATE app.analyses AS job SET claimed_at=clock_timestamp(),
 report=(report-'retryAt'-'error')||jsonb_build_object('status','RUNNING','attempts',coalesce((report->>'attempts')::int,0)+1)
 FROM next WHERE job.id=next.id AND job.project_id=next.project_id RETURNING 'A-'||job.id::text AS id,job.project_id AS project,job.claimed_at`, scope, scope).Scan(&job)
	if result.Error != nil || result.RowsAffected == 0 {
		return false, result.Error
	}
	db = db.WithContext(project.WithID(db.Statement.Context, job.Project))
	id := job.ID
	report, err := Find(db, id, false)
	if err != nil {
		return true, err
	}
	// 先读取项目修订号，再取分析输入。期间新发布的需求可能包含报告尚未引用的冲突。
	if err := db.Raw("SELECT knowledge_revision FROM app.projects WHERE id=?", job.Project).Scan(&report.KnowledgeRevision).Error; err != nil {
		return true, err
	}
	cards, err := requirement.Cards(db)
	if err != nil {
		return true, err
	}
	inputs, err := priorInputs(db, report)
	if err != nil {
		return true, err
	}
	if report.Attempts > 3 {
		report.PauseReason = "RETRY_LIMIT"
		report.Attempts = 3
		report.Status = "PAUSED"
		report.Error = "分析多次中断，请检查服务后恢复"
	} else if cards[report.Requirement].Version != report.Base {
		report.Status = "STALE"
	} else if err := analyzeUsing(aiclient.WithReport(db, report.ID, report.Attempts), report, cards, job.Project == project.ID, &inputs, model); err != nil {
		retryFailure(report, err, time.Now().UTC())
	} else {
		if err := addReviewReasons(db, report, cards); err != nil {
			return true, err
		}
	}
	return true, db.Transaction(func(tx *gorm.DB) error {
		// 与草稿保存、审批共用同一个项目锁，防止刚核对完版本，写回前又被别人更新。
		var revision int64
		if err := tx.Raw("SELECT knowledge_revision FROM app.projects WHERE id=? FOR UPDATE", project.Current(tx)).Scan(&revision).Error; err != nil {
			return err
		}
		// 并发审批可能已经使提案失效，旧的分析结果不能覆盖新的状态。
		current, err := Find(tx, id, true)
		if err != nil {
			return err
		}
		if current.Status != "RUNNING" || current.Version != report.Version {
			return nil
		}
		// 重领任务不改变报告版本。锁定报告后再核对领取时间，避免超时的旧进程抢先写回。
		var ownsLease bool
		if err := tx.Raw("SELECT claimed_at=? FROM app.analyses WHERE project_id=? AND 'A-'||id::text=?", job.ClaimedAt, job.Project, id).Scan(&ownsLease).Error; err != nil || !ownsLease {
			return err
		}
		if report.Status == "WAITING" || report.Status == "READY" {
			if inputs.Rules != "" {
				if err := saveInputs(tx, report.ID, inputs); err != nil {
					return err
				}
			}
			if revision != report.KnowledgeRevision {
				if report.BatchID != "" {
					// 运行时有新知识发布，放弃这次结果，重新领取同一任务。
					current.Status = "QUEUED"
					return Save(tx, current)
				}
				report.Status, report.Groups[0].Status = "STALE", "STALE"
				return Save(tx, report)
			}
			fresh, err := requirement.Cards(tx)
			if err != nil {
				return err
			}
			if !InputsCurrent(report, fresh) {
				report.Status, report.Groups[0].Status = "STALE", "STALE"
			}
		}
		return Save(tx, report)
	})
}

// 人工关系只补充依据，不能增加可执行的修改。
func addReviewReasons(db *gorm.DB, report *project.Report, cards map[string]project.Card) error {
	links, err := knowledge.ReviewReasons(db, cards[report.Requirement], cards)
	if err != nil {
		return err
	}
	for index := range report.Findings {
		item := &report.Findings[index]
		if reason, ok := links[item.Source]; ok {
			item.Reason += " " + reason
			delete(links, item.Source)
		}
	}
	report.Findings = mergeReferences(report.Findings, links, cards)
	return nil
}

// 本地 API 进程启动一个消费循环，重启后也会继续领取未完成的任务。
func Work(ctx context.Context, db *gorm.DB) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := ProcessNext(db.WithContext(ctx)); err != nil {
				log.Printf("领取分析任务失败: %v", err)
			}
		}
	}
}
