package knowledge

import (
	"fmt"

	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

type Relation struct {
	ID            int64  `json:"id"`
	Proposer      string `json:"proposer,omitempty"`
	Reviewer      string `json:"reviewer,omitempty"`
	ClosedBy      string `json:"closedBy,omitempty"`
	CloseReason   string `json:"closeReason,omitempty"`
	Source        string `json:"source"`
	SourceVersion int    `json:"sourceVersion"`
	Target        string `json:"target"`
	TargetVersion int    `json:"targetVersion"`
	Kind          string `json:"kind"`
	Evidence      string `json:"evidence"`
	Origin        string `json:"origin"`
	Confirmed     bool   `json:"confirmed"`
	Historical    bool   `json:"historical"`
}

// 每次分析都从数据库读取已生效的人工关系。即使原文没有变化，关系也可能刚被确认或停用。
func ReviewReasons(db *gorm.DB, target project.Card, cards map[string]project.Card) (map[string]string, error) {
	reasons := map[string]string{}
	if target.Status != "CONFIRMED" {
		return reasons, nil
	}
	var links []Relation
	err := db.Raw(`SELECT source,source_version,target,target_version,kind FROM app.relations
        WHERE project_id=? AND confirmed AND origin='MANUAL' AND valid_until IS NULL
        AND ((source=? AND source_version=?) OR (target=? AND target_version=?)) ORDER BY source,target,kind`,
		project.Current(db), target.ID, target.Version, target.ID, target.Version).Scan(&links).Error
	if err != nil {
		return nil, err
	}
	for _, link := range links {
		other, version := link.Source, link.SourceVersion
		if other == target.ID {
			other, version = link.Target, link.TargetVersion
		}
		if card := cards[other]; card.Status == "CONFIRMED" && card.Version == version {
			reasons[other] += fmt.Sprintf("已确认的%s关系 %s v%d → %s v%d。", kindNames[link.Kind], link.Source, link.SourceVersion, link.Target, link.TargetVersion)
		}
	}
	return reasons, nil
}

// 调用方已经锁住项目，需求、任务和关系使用同一审批事务。只关闭版本变化的边。
func Refresh(tx *gorm.DB, report project.Report) error {
	pid := project.Current(tx)
	if err := tx.Exec(`UPDATE app.relations rel SET valid_until=now(),close_reason='需求版本更新'
        FROM app.requirements req WHERE rel.project_id=? AND req.project_id=rel.project_id
        AND rel.valid_until IS NULL AND ((rel.source=req.code AND rel.source_version<>req.version)
        OR (rel.target=req.code AND rel.target_version<>req.version))`, pid).Error; err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO app.relations(project_id,source,source_version,target,target_version,evidence,kind,origin,confirmed)
        SELECT dep.*,'DEPENDS','REFERENCE',true FROM app.explicit_dependencies dep WHERE project_id=?
        ON CONFLICT DO NOTHING`, pid).Error; err != nil {
		return err
	}
	// 人工批准的联动修改可追溯到同一份报告。仅被分析提及的候选项不能自动变成依赖。
	for _, change := range report.Groups[0].Changes {
		if change.ID == report.Requirement {
			continue
		}
		if err := tx.Exec(`INSERT INTO app.relations(project_id,source,source_version,target,target_version,evidence,kind,origin,confirmed)
            SELECT src.project_id,src.code,src.version,dst.code,dst.version,?,'SOURCE','REVIEW',true
            FROM app.requirements src JOIN app.requirements dst ON src.project_id=dst.project_id
            WHERE src.project_id=? AND src.code=? AND dst.code=?`, report.ID, pid, change.ID, report.Requirement).Error; err != nil {
			return err
		}
	}
	return nil
}
