package knowledge

import (
	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

// 修订号、操作来源和旧报告状态在调用者的同一事务里提交。运行中的报告写回时也会复查修订号。
func AdvanceRevision(tx *gorm.DB, action, reportID string, relationID int64) error {
	pid := project.Current(tx)
	if err := tx.Exec(`WITH updated AS (
        UPDATE app.projects SET knowledge_revision=knowledge_revision+1 WHERE id=? RETURNING id,knowledge_revision
    ) INSERT INTO app.knowledge_changes(project_id,revision,action,analysis_id,relation_id)
      SELECT id,knowledge_revision,?,nullif(substr(?::text,3),'')::bigint,nullif(?::bigint,0) FROM updated`,
		pid, action, reportID, relationID).Error; err != nil {
		return err
	}
	return tx.Exec(`UPDATE app.analyses SET report=jsonb_set(jsonb_set(report,'{status}','"STALE"'),'{groups,0,status}','"STALE"')
        WHERE project_id=? AND report->>'status' IN ('WAITING','READY')`, pid).Error
}
