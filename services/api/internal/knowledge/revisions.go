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
	// 人工关系只参与相邻需求的核对。两端都不属于本组来源或修改范围时，
	// 记录连续核对的修订号，保留最初分析的知识版本及成员答复。
	if action == "CONFIRM" || action == "RETIRE" {
		if err := tx.Exec(`UPDATE app.analyses a SET report=jsonb_set(a.report,'{checkedRevision}',to_jsonb(p.knowledge_revision))
		FROM app.projects p JOIN app.relations r ON r.project_id=p.id
		WHERE a.project_id=p.id AND p.id=? AND r.id=? AND a.report->>'status' IN ('WAITING','READY')
		AND COALESCE((a.report->>'checkedRevision')::bigint,(a.report->>'knowledgeRevision')::bigint)=p.knowledge_revision-1
		AND a.report->>'requirementId' NOT IN (r.source,r.target)
		AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(NULLIF(a.report->'findings','null')) f
		  WHERE f->>'sourceId' IN (r.source,r.target))
		AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(a.report->'groups') g,
		  jsonb_array_elements(g->'changes') c WHERE c->>'resourceId' IN (r.source,r.target))`, pid, relationID).Error; err != nil {
			return err
		}
	}
	return tx.Exec(`UPDATE app.analyses a SET report=jsonb_set(jsonb_set(report,'{status}','"STALE"'),'{groups,0,status}','"STALE"')
        FROM app.projects p WHERE p.id=a.project_id AND p.id=? AND report->>'status' IN ('WAITING','READY')
        AND (report->>'checkedRevision')::bigint IS DISTINCT FROM p.knowledge_revision`, pid).Error
}
