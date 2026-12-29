package workspace

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
)

type Item struct {
	Workspace string `json:"workspace"`
	Project   string `json:"project"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Source    string `json:"source"`
	Criterion int    `json:"criterion"`
}

func Inbox(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		items := []Item{}
		// 所有分支共用当前权限。按 PR 分别取最新 CI，其他 PR 的成功不能清除本次失败。
		err := db.WithContext(ctx.Request.Context()).Raw(`WITH visible AS (
            SELECT p.id,'P-'||p.number AS project,p.name,'W-'||w.number AS workspace,m.role,m.user_id
            FROM app.project_members m JOIN app.projects p ON p.id=m.project_id
            JOIN app.workspaces w ON w.id=p.workspace_id WHERE m.user_id=?
        ), checks AS (
          SELECT DISTINCT ON (e.requirement_id,e.version,e.criterion,e.pull_url,e.check_key)
            r.project_id,r.title,r.code,e.version,e.id,e.criterion,e.pull_url,e.outcome,
            CASE WHEN e.check_key<>'' THEN e.note END AS check_label
          FROM app.acceptance_events e JOIN app.requirements r ON r.id=e.requirement_id AND r.version=e.version
          JOIN visible v ON v.id=r.project_id
          WHERE e.kind='CI' AND NOT EXISTS(
            SELECT 1 FROM app.acceptance_events returned WHERE returned.requirement_id=e.requirement_id
            AND returned.version=e.version AND returned.criterion=e.criterion AND returned.kind='RETURN' AND returned.id>e.id
          ) AND (v.role='Owner' OR EXISTS(SELECT 1 FROM app.tasks t
            WHERE t.project_id=v.id AND t.code=r.code AND t.source_version=e.version AND t.assignee=v.user_id))
          ORDER BY e.requirement_id,e.version,e.criterion,e.pull_url,e.check_key,e.id DESC
        ) SELECT v.workspace,v.project,v.name,'TASK' AS kind,t.id::text AS id,t.title,
            concat_ws(' · ',t.status,t.priority||'优先级',to_char(t.due_date,'YYYY-MM-DD')) AS detail,
            '' AS source,0 AS criterion
          FROM visible v JOIN app.tasks t ON t.project_id=v.id AND t.assignee=v.user_id WHERE t.status<>'已完成'
        UNION ALL
        SELECT v.workspace,v.project,v.name,a.report->>'status','A-'||a.id,r.title,
          concat_ws(' · ', r.code, 'A-'||a.id, g.data->>'id',
            CASE WHEN a.report->>'status'='WAITING'
              THEN jsonb_array_length(g.data->'blockedBy')||' 项待答' END,
            jsonb_array_length(g.data->'changes')||' 条需求'),'',0
          FROM visible v JOIN app.analyses a ON a.project_id=v.id
          CROSS JOIN LATERAL (SELECT a.report->'groups'->0 AS data) g
          JOIN app.requirements r ON r.project_id=v.id AND r.code=a.report->>'requirementId'
          WHERE v.role IN ('Owner','Admin') AND a.report->>'status' IN ('WAITING','READY')
        UNION ALL
        SELECT v.workspace,v.project,v.name,'CI',e.id::text,e.title,
          concat_ws(' · ',e.code,'第 '||(e.criterion+1)||' 项',NULLIF(e.pull_url,''),e.check_label),
          e.code||'/'||e.version,e.criterion
          FROM checks e JOIN visible v ON e.project_id=v.id WHERE e.outcome='FAILURE'
        UNION ALL
        SELECT v.workspace,v.project,v.name,'MERGE',e.id::text,r.title,
          concat_ws(' · ',r.code,'第 '||(e.criterion+1)||' 项',e.pull_url),
          r.code||'/'||r.version,e.criterion
          FROM visible v JOIN app.requirements r ON r.project_id=v.id
          JOIN app.acceptance_events e ON e.requirement_id=r.id AND e.version=r.version
          WHERE v.role='Owner' AND e.kind='MERGE' AND NOT EXISTS (
            SELECT 1 FROM app.acceptance_events d WHERE d.requirement_id=e.requirement_id AND d.version=e.version
            AND d.criterion=e.criterion AND d.id>e.id AND d.kind IN ('PASS','RETURN'))
        ORDER BY project,kind,id`, ctx.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	}
}
