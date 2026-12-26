package knowledge

import (
	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

type Relation struct {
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

// 调用方已经锁住项目，需求、任务和关系使用同一审批事务。只关闭版本变化的边。
func Refresh(tx *gorm.DB, report project.Report) error {
	pid := project.Current(tx)
	if err := tx.Exec(`UPDATE app.relations rel SET valid_until=now()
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
