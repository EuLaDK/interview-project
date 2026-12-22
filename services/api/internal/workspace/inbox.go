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
          SELECT DISTINCT ON (e.requirement_id,e.version,e.criterion,e.pull_url)
            r.project_id,r.title,r.code,e.version,e.id,e.criterion,e.pull_url,e.outcome
          FROM app.acceptance_events e JOIN app.requirements r ON r.id=e.requirement_id AND r.version=e.version
          JOIN visible v ON v.id=r.project_id
          WHERE e.kind='CI' AND (v.role='Owner' OR EXISTS(SELECT 1 FROM app.tasks t
            WHERE t.project_id=v.id AND t.code=r.code AND t.source_version=e.version AND t.assignee=v.user_id))
          ORDER BY e.requirement_id,e.version,e.criterion,e.pull_url,e.id DESC
        ) SELECT v.workspace,v.project,v.name,'TASK' AS kind,t.id::text AS id,t.title,
            concat_ws(' · ',t.status,t.priority||'优先级',to_char(t.due_date,'YYYY-MM-DD')) AS detail,
            '' AS source,0 AS criterion
          FROM visible v JOIN app.tasks t ON t.project_id=v.id AND t.assignee=v.user_id WHERE t.status<>'已完成'
        UNION ALL
        SELECT v.workspace,v.project,v.name,a.report->>'status','A-'||a.id,r.title,r.code,'',0
          FROM visible v JOIN app.analyses a ON a.project_id=v.id
          JOIN app.requirements r ON r.project_id=v.id AND r.code=a.report->>'requirementId'
          WHERE v.role IN ('Owner','Admin') AND a.report->>'status' IN ('WAITING','READY')
        UNION ALL
        SELECT v.workspace,v.project,v.name,'CI',e.id::text,e.title,
          concat_ws(' · ',e.code,'第 '||(e.criterion+1)||' 项',NULLIF(e.pull_url,'')),
          e.code||'/'||e.version,e.criterion
          FROM checks e JOIN visible v ON e.project_id=v.id WHERE e.outcome='FAILURE'
        ORDER BY project,kind,id`, ctx.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	}
}
