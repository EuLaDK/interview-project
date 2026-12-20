package task

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func List(db *gorm.DB) ([]project.Task, error) {
	tasks := []project.Task{}
	err := db.Raw(`SELECT t.id,t.code,t.title,t.status,t.source_version,t.priority,t.version,
 to_char(t.due_date,'YYYY-MM-DD') AS due_date,u.email AS assignee
 FROM app.tasks t LEFT JOIN app.users u ON u.id=t.assignee WHERE t.project_id=? ORDER BY t.id`, project.Current(db)).Scan(&tasks).Error
	return tasks, err
}

type edit struct {
	Title, Status, Priority, Assignee, DueDate, Code string
	ExpectedVersion                                  int
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
	save := func(ctx *gin.Context) {
		input, ok := httpapi.Bind[edit](ctx)
		if !ok {
			return
		}
		input.Title = strings.TrimSpace(input.Title)
		if !httpapi.Valid(input.Title, 160) || (input.Status != "待处理" && input.Status != "进行中" && input.Status != "已完成") || (input.Priority != "高" && input.Priority != "中" && input.Priority != "低") {
			httpapi.Fail(ctx, 400, "INVALID", "请检查任务名称、状态和优先级")
			return
		}
		if _, err := time.Parse(time.DateOnly, input.DueDate); input.DueDate != "" && err != nil {
			httpapi.Fail(ctx, 400, "INVALID", "截止日期无效")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		// 编辑器中的成员和来源来自浏览器。写入时重新限定到当前项目，避免接受外部账号和错误的需求编号。
		var member, source int
		if input.Assignee != "" {
			if httpapi.DatabaseError(ctx, conn.Raw(`SELECT count(*) FROM app.project_members m JOIN app.users u ON u.id=m.user_id WHERE m.project_id=? AND u.email=? AND m.role<>'Viewer'`, project.Current(conn), input.Assignee).Scan(&member).Error) {
				return
			}
			if member != 1 {
				httpapi.Fail(ctx, 400, "INVALID", "负责人不在项目中")
				return
			}
		}
		if input.Code != "" {
			if httpapi.DatabaseError(ctx, conn.Raw("SELECT version FROM app.requirements WHERE project_id=? AND code=?", project.Current(conn), input.Code).Scan(&source).Error) {
				return
			}
			if source == 0 {
				httpapi.Fail(ctx, 400, "INVALID", "找不到来源需求")
				return
			}
		}
		if ctx.Param("id") == "" {
			var id int64
			err := conn.Raw(`INSERT INTO app.tasks(project_id,title,status,priority,assignee,due_date,code,source_version)
 VALUES (?,?,?,?,(SELECT id FROM app.users WHERE email=?),NULLIF(?,'')::date,NULLIF(?,''),NULLIF(?,0)) RETURNING id`, project.Current(conn), input.Title, input.Status, input.Priority, input.Assignee, input.DueDate, input.Code, source).Scan(&id).Error
			if !httpapi.DatabaseError(ctx, err) {
				ctx.JSON(201, gin.H{"id": id})
			}
			return
		}
		id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
		if err != nil || id <= 0 || input.ExpectedVersion <= 0 {
			httpapi.Fail(ctx, 400, "INVALID", "请检查任务编号和版本")
			return
		}
		// 仅在换绑需求时刷新来源版本，普通的看板拖动不能悄悄改变历史依据。
		result := conn.Exec(`UPDATE app.tasks SET title=?,status=?,priority=?,assignee=(SELECT id FROM app.users WHERE email=?),due_date=NULLIF(?,'')::date,
 source_version=CASE WHEN code IS DISTINCT FROM NULLIF(?,'') THEN NULLIF(?,0) ELSE source_version END,code=NULLIF(?,''),version=version+1
 WHERE project_id=? AND id=? AND version=?`, input.Title, input.Status, input.Priority, input.Assignee, input.DueDate, input.Code, source, input.Code, project.Current(conn), id, input.ExpectedVersion)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected == 0 {
			httpapi.Fail(ctx, 409, "TASK_CHANGED", "任务已更新，请重新打开任务")
			return
		}
		ctx.JSON(200, gin.H{"id": id})
	}
	api.POST("/tasks", save)
	api.PATCH("/tasks/:id", save)
}
