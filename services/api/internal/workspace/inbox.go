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
}

func Inbox(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		items := []Item{}
		// 两个分支共用可访问项目集合。即使旧任务还写着本人的 ID，撤权后也不会出现在工作台。
		err := db.WithContext(ctx.Request.Context()).Raw(`WITH visible AS (
            SELECT p.id,'P-'||p.number AS project,p.name,'W-'||w.number AS workspace,m.role,m.user_id
            FROM app.project_members m JOIN app.projects p ON p.id=m.project_id
            JOIN app.workspaces w ON w.id=p.workspace_id WHERE m.user_id=?
        ) SELECT v.workspace,v.project,v.name,'TASK' AS kind,t.id::text AS id,t.title,
            concat_ws(' · ',t.status,t.priority||'优先级',to_char(t.due_date,'YYYY-MM-DD')) AS detail
          FROM visible v JOIN app.tasks t ON t.project_id=v.id AND t.assignee=v.user_id WHERE t.status<>'已完成'
        UNION ALL
        SELECT v.workspace,v.project,v.name,a.report->>'status','A-'||a.id,r.title,r.code
          FROM visible v JOIN app.analyses a ON a.project_id=v.id
          JOIN app.requirements r ON r.project_id=v.id AND r.code=a.report->>'requirementId'
          WHERE v.role IN ('Owner','Admin') AND a.report->>'status' IN ('WAITING','READY')
        ORDER BY project,kind,id`, ctx.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	}
}
