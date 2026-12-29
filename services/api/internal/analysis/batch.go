package analysis

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"slices"
	"strings"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
)

// 与审批共用已持有的项目锁。只将当前批次尚未改版的提案重新排队，
// 发布事务内不调用分析服务，原提案、旧答复和原有回执均保留。
func RequeueBatch(tx *gorm.DB, applied *project.Report) error {
	if applied.BatchID == "" {
		return nil
	}
	var rows []string
	if err := tx.Raw(`SELECT a.report::text FROM app.analyses a
 JOIN app.requirements r ON r.project_id=a.project_id AND r.code=a.report->>'requirementId'
 WHERE a.project_id=? AND a.report->>'batchId'=? AND a.report->>'status'='STALE'
 AND r.version=(a.report->>'baseVersion')::int AND (r.status='CONFIRMED' OR (r.status='DRAFT' AND r.description=a.report->>'proposedDescription'))
 AND NOT EXISTS(SELECT 1 FROM app.analyses child WHERE child.project_id=a.project_id AND child.report->>'previousReport'=a.report->>'id')
 ORDER BY a.id FOR UPDATE OF a`, project.Current(tx), applied.BatchID).Scan(&rows).Error; err != nil {
		return err
	}
	for _, raw := range rows {
		var previous project.Report
		if err := json.Unmarshal([]byte(raw), &previous); err != nil {
			return err
		}
		next := successorOf(&previous, previous.Base)
		next.TriggeredBy = applied.ID
		if err := create(tx, next, applied.ApprovedBy); err != nil {
			return err
		}
	}
	return nil
}

type draftInput struct {
	ProposedDescription *string
	Code                string
	ExpectedVersion     int
}

// 修改正文后用同批每个组的最新提案检测环。已发布的需求按正式来源处理。
func refreshDependencies(tx *gorm.DB, next *project.Report) error {
	var rows []string
	if err := tx.Raw(`SELECT DISTINCT ON (report->>'groupId') report::text FROM app.analyses
 WHERE project_id=? AND report->>'batchId'=? ORDER BY report->>'groupId',id DESC`, project.Current(tx), next.BatchID).Scan(&rows).Error; err != nil {
		return err
	}
	cards, err := requirement.Cards(tx)
	if err != nil {
		return err
	}
	byCode := map[string]string{}
	edges := map[string][]string{}
	for _, raw := range rows {
		var item project.Report
		if err := json.Unmarshal([]byte(raw), &item); err != nil {
			return err
		}
		byCode[item.Requirement] = item.GroupID
		edges[item.GroupID] = item.Prerequisites
	}
	next.Prerequisites = nil
	for _, match := range referencePattern.FindAllStringSubmatch(next.Proposal, -1) {
		if cards[match[1]].Status == "CONFIRMED" && byCode[match[1]] == "" {
			continue
		}
		upstream := byCode[match[1]]
		if upstream == "" {
			return errRecheck
		}
		if !slices.Contains(next.Prerequisites, upstream) {
			next.Prerequisites = append(next.Prerequisites, upstream)
		}
	}
	seen := map[string]bool{}
	queue := slices.Clone(next.Prerequisites)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if id == next.GroupID {
			return errRecheck
		}
		if !seen[id] {
			seen[id] = true
			queue = append(queue, edges[id]...)
		}
	}
	return nil
}

var errBatch = errors.New("请核对版本与引用。正式需求须填写新正文，草稿沿用已保存内容，不能重复选择或循环引用")

// 分组和依赖都由服务器生成，每组复用独立的分析任务、版本和审批回执。
func draftGroups(items []draftInput, cards map[string]project.Card) ([]*project.Report, error) {
	byCode := map[string]*project.Report{}
	reports := make([]*project.Report, 0, len(items))
	for i, item := range items {
		card := cards[item.Code]
		if card.Version != item.ExpectedVersion || byCode[item.Code] != nil {
			return nil, errBatch
		}
		proposal := card.Description
		switch card.Status {
		case "DRAFT":
			if item.ProposedDescription != nil {
				return nil, errBatch
			}
		case "CONFIRMED":
			if item.ProposedDescription == nil {
				return nil, errBatch
			}
			proposal = strings.TrimSpace(*item.ProposedDescription)
			if !httpapi.Valid(proposal, 12000) || proposal == card.Description {
				return nil, errBatch
			}
		default:
			return nil, errBatch
		}
		report := &project.Report{Requirement: item.Code, Base: card.Version, Version: 1, Status: "QUEUED", Proposal: proposal, GroupID: fmt.Sprintf("G-%d", i+1), Groups: []project.Group{}, Findings: []project.Finding{}}
		reports = append(reports, report)
		byCode[item.Code] = report
	}
	visiting, done := map[string]bool{}, map[string]bool{}
	var visit func(*project.Report) bool
	visit = func(report *project.Report) bool {
		if done[report.GroupID] {
			return true
		}
		if visiting[report.GroupID] {
			return false
		}
		visiting[report.GroupID] = true
		for _, match := range referencePattern.FindAllStringSubmatch(report.Proposal, -1) {
			if cards[match[1]].Status == "CONFIRMED" && byCode[match[1]] == nil {
				continue
			}
			upstream := byCode[match[1]]
			if upstream == nil || !visit(upstream) {
				return false
			}
			if !slices.Contains(report.Prerequisites, upstream.GroupID) {
				report.Prerequisites = append(report.Prerequisites, upstream.GroupID)
			}
		}
		done[report.GroupID] = true
		return true
	}
	for _, report := range reports {
		if !visit(report) {
			return nil, errBatch
		}
	}
	return reports, nil
}

func batchDrafts(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		input, ok := httpapi.Bind[struct{ Items []draftInput }](c)
		if !ok {
			return
		}
		if len(input.Items) < 2 || len(input.Items) > 20 {
			httpapi.Fail(c, 400, "INVALID", "请选择 2 至 20 条需求")
			return
		}
		key := c.GetHeader("Idempotency-Key")
		if !httpapi.Valid(key, 128) {
			httpapi.Fail(c, 400, "INVALID", "缺少批次请求编号")
			return
		}
		body, err := json.Marshal(input.Items)
		if httpapi.DatabaseError(c, err) {
			return
		}
		digest := sha256.Sum256(body)
		var reports []*project.Report
		err = db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT id FROM app.projects WHERE id=? FOR UPDATE", project.Current(tx)).Error; err != nil {
				return err
			}
			if err := lockMember(tx, c, false); err != nil || c.IsAborted() {
				return err
			}
			pid, user := project.Current(tx), c.GetString("userID")
			var prior struct {
				Batch  string
				Digest []byte
			}
			if err := tx.Raw("SELECT 'A-'||first_id AS batch,request_digest AS digest FROM app.analysis_batches WHERE project_id=? AND user_id=? AND request_key=?", pid, user, key).Scan(&prior).Error; err != nil {
				return err
			}
			if prior.Batch != "" {
				if !bytes.Equal(prior.Digest, digest[:]) {
					return errBatchKey
				}
				var rows []string
				if err := tx.Raw("SELECT report::text FROM app.analyses WHERE project_id=? AND report->>'batchId'=? AND report->>'previousReport' IS NULL ORDER BY id", pid, prior.Batch).Scan(&rows).Error; err != nil {
					return err
				}
				if len(rows) != len(input.Items) {
					return errBatchKey
				}
				for _, raw := range rows {
					var report project.Report
					if err := json.Unmarshal([]byte(raw), &report); err != nil {
						return err
					}
					reports = append(reports, &report)
				}
				return nil
			}
			cards, err := requirement.Cards(tx)
			if err != nil {
				return err
			}
			reports, err = draftGroups(input.Items, cards)
			if err != nil {
				return err
			}
			if project.Current(tx) == project.ID {
				selected := map[string]bool{}
				for _, r := range reports {
					selected[r.Requirement] = true
				}
				if selected["REQ-008"] && (selected["REQ-012"] || selected["REQ-015"] || selected["REQ-018"]) {
					return errBatch
				}
			}
			for i, report := range reports {
				if i > 0 {
					report.BatchID = reports[0].ID
				}
				if err := create(tx, report, c.GetString("email")); err != nil {
					return err
				}
				if i == 0 {
					report.BatchID = report.ID
					if err := Save(tx, report); err != nil {
						return err
					}
				}
			}
			return tx.Exec("INSERT INTO app.analysis_batches(project_id,user_id,request_key,request_digest,first_id) VALUES(?,?,?,?,?::bigint)", pid, user, key, digest[:], reports[0].ID[2:]).Error
		})
		if c.IsAborted() {
			return
		}
		if err == errBatch {
			httpapi.Fail(c, 409, "BATCH_CONFLICT", err.Error())
			return
		}
		if err == errBatchKey {
			httpapi.Fail(c, 409, "KEY_REUSED", err.Error())
			return
		}
		if !httpapi.DatabaseError(c, err) {
			c.JSON(202, gin.H{"batchId": reports[0].ID, "reports": reports})
		}
	}
}

var errBatchKey = errors.New("该请求编号已用于其他批次，请核对原提交")
