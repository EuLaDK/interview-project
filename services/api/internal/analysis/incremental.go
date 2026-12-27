package analysis

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/project"
)

// 只有逐来源独立执行的本地规则可以复用。规则语义更新时必须同步升级版本。
const ruleVersion = "local-independent-v1"

type ruleInputs struct {
	Rules    string
	Versions map[string]int
	Findings []project.Finding
}

func priorInputs(db *gorm.DB, report *project.Report) (ruleInputs, error) {
	var old ruleInputs
	if report.PreviousReport == "" {
		return old, nil
	}
	var raw string
	result := db.Raw(`SELECT rule_inputs::text FROM app.analyses WHERE project_id=? AND 'A-'||id::text=?
 AND report->>'requirementId'=? AND report->>'proposedDescription'=? AND (report->>'baseVersion')::int=? AND rule_inputs IS NOT NULL`,
		project.Current(db), report.PreviousReport, report.Requirement, report.Proposal, report.Base).Scan(&raw)
	if result.Error != nil || result.RowsAffected == 0 {
		return old, result.Error
	}
	if err := json.Unmarshal([]byte(raw), &old); err != nil || old.Rules != ruleVersion {
		return ruleInputs{}, nil
	}
	return old, nil
}

func splitInputs(sources map[string]string, cards map[string]project.Card, old ruleInputs) (map[string]string, []project.Finding) {
	delta := map[string]string{}
	for code, text := range sources {
		if old.Versions[code] != cards[code].Version {
			delta[code] = text
		}
	}
	retained := []project.Finding{}
	for _, finding := range old.Findings {
		text, visible := sources[finding.Source]
		if !visible {
			continue
		}
		if _, changed := delta[finding.Source]; changed {
			continue
		}
		if text != finding.Quote {
			delta[finding.Source] = text
			continue
		}
		retained = append(retained, finding)
	}
	return delta, retained
}

func ordinaryFindings(db *gorm.DB, report *project.Report, cards map[string]project.Card, sources map[string]string, inputs *ruleInputs) ([]project.Finding, error) {
	delta, retained := splitInputs(sources, cards, *inputs)
	if len(delta) > 0 {
		updates, err := aiclient.Analyze(db, report.Proposal, delta, report.Requirement, false)
		if err != nil {
			return nil, err
		}
		for _, item := range updates {
			if _, ok := delta[item.Source]; !ok {
				return nil, errors.New("分析结果超出本次复核范围")
			}
		}
		retained = append(retained, updates...)
	}
	// 恢复全量分析的确定顺序。保留的是合并关系、人工答复之前的原始规则判断。
	slices.SortFunc(retained, func(a, b project.Finding) int { return strings.Compare(a.Source, b.Source) })
	report.ReusedSources = len(sources) - len(delta)
	report.CheckedSources = len(delta)
	*inputs = ruleInputs{Rules: ruleVersion, Versions: map[string]int{}, Findings: slices.Clone(retained)}
	for code := range sources {
		inputs.Versions[code] = cards[code].Version
	}
	return retained, nil
}

func saveInputs(tx *gorm.DB, id string, inputs ruleInputs) error {
	body, err := json.Marshal(inputs)
	if err != nil {
		return err
	}
	return tx.Exec("UPDATE app.analyses SET rule_inputs=?::jsonb WHERE project_id=? AND 'A-'||id::text=?", string(body), project.Current(tx), id).Error
}
