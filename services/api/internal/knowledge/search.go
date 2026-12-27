package knowledge

import (
	"regexp"
	"slices"
	"strings"

	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

// 只向排序服务发送当前受众能看到的两端编号。关系原文和审批信息保留在 Go。
type SearchLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Kind   string `json:"kind"`
}

var documentReference = regexp.MustCompile(`\[(REQ-[0-9]+)\]`)

func SearchLinks(db *gorm.DB, cards map[string]project.Card, versions map[string]int) ([]SearchLink, error) {
	links := []SearchLink{}
	var rows []Relation
	// 仅纳入已确认且两端修订匹配的边。即使后台暂时留下了旧记录，也不能据此扩展候选。
	err := db.Raw(`SELECT source,source_version,target,target_version,kind FROM app.relations
        WHERE project_id=? AND confirmed AND valid_until IS NULL ORDER BY source,target,kind`, project.Current(db)).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if versions[row.Source] == row.SourceVersion && versions[row.Target] == row.TargetVersion {
			links = append(links, SearchLink{row.Source, row.Target, row.Kind})
		}
	}
	// 文档卡片动态跟随需求最新版，使用已过滤的当前文档正文，不从历史快照扩展。
	var documents []string
	for code := range versions {
		if strings.HasPrefix(code, "DOC-") {
			documents = append(documents, code)
		}
	}
	slices.Sort(documents)
	for _, code := range documents {
		seen := map[string]bool{}
		for _, match := range documentReference.FindAllStringSubmatch(cards[code].Description, -1) {
			target := match[1]
			if versions[target] > 0 && !seen[target] {
				links = append(links, SearchLink{code, target, "DOCUMENT"})
				seen[target] = true
			}
		}
	}
	return links, nil
}

// 允许从关系两端发现对方，展示时仍返回原始方向。
func Path(links []SearchLink, via, code string) *SearchLink {
	for index, link := range links {
		if (link.Source == via && link.Target == code) || (link.Target == via && link.Source == code) {
			return &links[index]
		}
	}
	return nil
}
