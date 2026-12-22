package analysis

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"traceplan/api/internal/project"
)

var referencePattern = regexp.MustCompile(`\[(REQ-[0-9]+)\]`)

// 仅从当前项目已确认的来源构造反向索引。箭头从引用方指向被引用方。
func referenceReasons(target project.Card, proposal string, sources map[string]string) map[string]string {
	incoming := make(map[string][]string)
	for id, text := range sources {
		for _, match := range referencePattern.FindAllStringSubmatch(text, -1) {
			incoming[match[1]] = append(incoming[match[1]], id)
		}
	}
	reasons := make(map[string]string)
	for id := range sources {
		token := "[" + id + "]"
		before, after := strings.Contains(target.Description, token), strings.Contains(proposal, token)
		if target.Status == "DRAFT" {
			before = false // 首次送审还没有正式发布的引用。
		}
		path := target.ID + " → " + id
		switch {
		case before && after:
			reasons[id] = "提案保留引用 " + path + "。"
		case before:
			reasons[id] = "提案移除引用 " + path + "，请核对原有依赖是否仍然成立。"
		case after:
			reasons[id] = "提案新增引用 " + path + "。"
		}
	}
	// 先记录全部直连项，再按编号选一条稳定的两跳路径，避免互引或多路径重复列出。
	direct := incoming[target.ID]
	slices.Sort(direct)
	direct = slices.Compact(direct)
	for _, id := range direct {
		reasons[id] += "现有反向引用 " + id + " → " + target.ID + "。"
	}
	for _, via := range direct {
		for _, id := range incoming[via] {
			if reasons[id] == "" {
				reasons[id] = "间接引用 " + id + " → " + via + " → " + target.ID + "，请核对变更是否影响该需求。"
			}
		}
	}
	return reasons
}

// 保留规则命中的风险级别和问题编号，引用提示本身不阻塞审批。
func mergeReferences(findings []project.Finding, links map[string]string, cards map[string]project.Card) []project.Finding {
	for index := range findings {
		item := &findings[index]
		if reason := links[item.Source]; reason != "" {
			if item.Kind == "REFERENCE" {
				item.Reason = reason
			} else {
				item.Reason += " " + reason
			}
			delete(links, item.Source)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(links)) {
		card := cards[id]
		findings = append(findings, project.Finding{
			Source: id, Version: card.Version, Quote: card.Description,
			Kind: "REFERENCE", Reason: links[id],
		})
	}
	return findings
}
