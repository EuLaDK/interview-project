package workspace

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
)

type Item struct {
	Read      bool   `json:"read"`
	Revision  string `json:"revision"`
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
		const query = `WITH visible AS (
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
        ), entries AS ( SELECT v.workspace,v.project,v.name,'TASK' AS kind,t.id::text AS id,t.title,
            concat_ws(' · ',t.status,t.priority||'优先级',to_char(t.due_date,'YYYY-MM-DD')) AS detail,
            '' AS source,0 AS criterion,t.version::text AS stamp
          FROM visible v JOIN app.tasks t ON t.project_id=v.id AND t.assignee=v.user_id WHERE t.status<>'已完成'
        UNION ALL
        SELECT v.workspace,v.project,v.name,CASE WHEN a.report->>'status'='READY' AND dep.missing IS NOT NULL
          THEN 'DEPENDENCY' ELSE a.report->>'status' END,'A-'||a.id,r.title,
          concat_ws(' · ', r.code, 'A-'||a.id, g.data->>'id',
            CASE WHEN a.report->>'status'='WAITING'
              THEN jsonb_array_length(g.data->'blockedBy')||' 项待答' END,
            jsonb_array_length(g.data->'changes')||' 条需求','等待 '||dep.missing,
            CASE WHEN assigned.user_id=v.user_id THEN '已指派给我' END),'',0,a.report->>'version'
          FROM visible v JOIN app.analyses a ON a.project_id=v.id
          CROSS JOIN LATERAL (SELECT a.report->'groups'->0 AS data) g
          CROSS JOIN LATERAL (
            SELECT string_agg(prereq,'、' ORDER BY prereq) AS missing
            FROM jsonb_array_elements_text(a.report->'prerequisites') prereq
            WHERE NOT EXISTS(SELECT 1 FROM app.analyses p WHERE p.project_id=a.project_id
              AND p.report->>'batchId'=a.report->>'batchId' AND p.report->>'groupId'=prereq
              AND p.report->>'status'='APPLIED')
          ) dep
          JOIN app.requirements r ON r.project_id=v.id AND r.code=a.report->>'requirementId'
          LEFT JOIN LATERAL (
            SELECT m.user_id FROM app.project_members m JOIN app.users u ON u.id=m.user_id
            WHERE m.project_id=v.id AND m.role IN ('Owner','Admin') AND u.email=a.report->>'reviewer'
          ) assigned ON true
          WHERE v.role IN ('Owner','Admin') AND a.report->>'status' IN ('WAITING','READY')
          AND (assigned.user_id IS NULL OR assigned.user_id=v.user_id)
        UNION ALL
        SELECT v.workspace,v.project,v.name,'PAUSED','A-'||a.id,r.title,
          concat_ws(' · ',r.code,'A-'||a.id,'已尝试 '||(a.report->>'attempts')||' 次',a.report->>'error'),'',0,a.report->>'version'
          FROM visible v JOIN app.analyses a ON a.project_id=v.id
          JOIN app.requirements r ON r.project_id=v.id AND r.code=a.report->>'requirementId'
          WHERE v.role IN ('Owner','Admin') AND a.report->>'status'='PAUSED'
            AND r.version=(a.report->>'baseVersion')::int
            AND NOT EXISTS(SELECT 1 FROM app.analyses b WHERE b.project_id=a.project_id AND b.report->>'previousReport'=a.report->>'id')
        UNION ALL
        SELECT v.workspace,v.project,v.name,'BUDGET',to_char(b.month,'YYYY-MM'),
          CASE WHEN cost.spent>=b.limit_cents::bigint*10000 THEN '本月付费额度已用尽' ELSE '本月费用达到预警线' END,
          concat_ws(' · ',to_char(b.month,'YYYY-MM')||' UTC','费用及预留 ¥'||round(cost.spent/1000000::numeric,6),
            '预算 ¥'||round(b.limit_cents/100::numeric,2),'预警线 '||b.warn_percent||'%'),'',0,b.version::text
          FROM visible v JOIN app.monthly_budgets b ON b.project_id=v.id
          CROSS JOIN LATERAL (
            SELECT coalesce(sum(u.cost_micros),0)+coalesce((SELECT sum(ceiling_micros) FROM app.model_reservations h
              WHERE h.project_id=v.id AND h.month=b.month AND h.state='HELD'),0) AS spent FROM app.model_usage u
            WHERE u.project_id=v.id AND u.created_at>=b.month::timestamp AT TIME ZONE 'UTC'
              AND u.created_at<(b.month+interval '1 month') AT TIME ZONE 'UTC'
          ) cost
          WHERE v.role='Owner' AND b.month=date_trunc('month',now() AT TIME ZONE 'UTC')::date
            AND cost.spent>=b.limit_cents::bigint*100*b.warn_percent
        UNION ALL
        SELECT v.workspace,v.project,v.name,'CI',e.id::text,e.title,
          concat_ws(' · ',e.code,'第 '||(e.criterion+1)||' 项',NULLIF(e.pull_url,''),e.check_label),
          e.code||'/'||e.version,e.criterion,e.id::text
          FROM checks e JOIN visible v ON e.project_id=v.id WHERE e.outcome='FAILURE'
        UNION ALL
        SELECT v.workspace,v.project,v.name,'MERGE',e.id::text,r.title,
          concat_ws(' · ',r.code,'第 '||(e.criterion+1)||' 项',e.pull_url),
          r.code||'/'||r.version,e.criterion,e.id::text
          FROM visible v JOIN app.requirements r ON r.project_id=v.id
          JOIN app.acceptance_events e ON e.requirement_id=r.id AND e.version=r.version
          WHERE v.role='Owner' AND e.kind='MERGE' AND NOT EXISTS (
            SELECT 1 FROM app.acceptance_events d WHERE d.requirement_id=e.requirement_id AND d.version=e.version
            AND d.criterion=e.criterion AND d.id>e.id AND d.kind IN ('PASS','RETURN'))
        ), notices AS (
          SELECT e.*,v.id AS project_id,v.user_id,md5(row_to_json(e)::text) AS revision
          FROM entries e JOIN visible v ON v.project=e.project
        ) `
		conn := db.WithContext(ctx.Request.Context())
		uid := ctx.GetString("userID")
		if ctx.Request.Method == "PUT" {
			input, ok := httpapi.Bind[struct{ Project, Kind, ID, Revision string }](ctx)
			if !ok {
				return
			}
			result := conn.Exec(query+`INSERT INTO app.inbox_reads(project_id,user_id,kind,item_id,revision)
				SELECT project_id,user_id,kind,id,revision FROM notices
				WHERE project=? AND kind=? AND id=? AND revision=?
				ON CONFLICT(project_id,user_id,kind,item_id) DO UPDATE SET revision=excluded.revision,read_at=clock_timestamp()`, uid, input.Project, input.Kind, input.ID, input.Revision)
			if httpapi.DatabaseError(ctx, result.Error) {
				return
			}
			if result.RowsAffected != 1 {
				httpapi.Fail(ctx, 409, "CHANGED", "待办已变化，请重新核对")
				return
			}
			ctx.JSON(200, gin.H{"ok": true})
			return
		}
		err := conn.Raw(query+`SELECT n.*,r.item_id IS NOT NULL AS read FROM notices n LEFT JOIN app.inbox_reads r
			ON r.project_id=n.project_id AND r.user_id=n.user_id AND r.kind=n.kind AND r.item_id=n.id AND r.revision=n.revision
			ORDER BY n.project,n.kind,n.id`, uid).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	}
}
