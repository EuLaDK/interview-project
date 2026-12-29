package task

import (
	"errors"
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
	err := db.Raw(`SELECT t.id,t.code,t.title,t.status,t.source_version,t.priority,t.version,t.iteration,t.target_release,t.issue_url,t.issue_state,
 EXISTS(SELECT 1 FROM app.task_plans p WHERE p.project_id=t.project_id AND p.code=t.code AND p.source_version=t.source_version) AS planned,
 COALESCE((SELECT json_agg(prerequisite ORDER BY prerequisite) FROM app.task_dependencies d WHERE d.project_id=t.project_id AND d.task_id=t.id),'[]') AS depends_on,
 to_char(t.due_date,'YYYY-MM-DD') AS due_date,u.email AS assignee
 FROM app.tasks t LEFT JOIN app.users u ON u.id=t.assignee WHERE t.project_id=? ORDER BY t.id`, project.Current(db)).Scan(&tasks).Error
	return tasks, err
}

type edit struct {
	IssueURL                                         *string
	Iteration, TargetRelease                         *string
	DependsOn                                        []int64
	Title, Status, Priority, Assignee, DueDate, Code string
	ExpectedVersion                                  int
	ExpectedSourceVersion                            *int
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
	registerPlan(api, db)
	save := func(ctx *gin.Context) {
		input, ok := httpapi.Bind[edit](ctx)
		if !ok {
			return
		}
		input.Title = strings.TrimSpace(input.Title)
		// 未传表示保留原排期，传空字符串才撤销排期。来源版本不随交付计划变化。
		for _, field := range []*string{input.Iteration, input.TargetRelease} {
			if field != nil {
				*field = strings.TrimSpace(*field)
				if *field != "" && !httpapi.Valid(*field, 64) {
					httpapi.Fail(ctx, 400, "INVALID", "迭代和目标版本不能超过 64 字")
					return
				}
			}
		}
		if !httpapi.Valid(input.Title, 160) || (input.Status != "待处理" && input.Status != "进行中" && input.Status != "已完成") || (input.Priority != "高" && input.Priority != "中" && input.Priority != "低") {
			httpapi.Fail(ctx, 400, "INVALID", "请检查任务名称、状态和优先级")
			return
		}
		if _, err := time.Parse(time.DateOnly, input.DueDate); input.DueDate != "" && err != nil {
			httpapi.Fail(ctx, 400, "INVALID", "截止日期无效")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		var id int64
		status := 200
		if ctx.Param("id") != "" {
			var err error
			id, err = strconv.ParseInt(ctx.Param("id"), 10, 64)
			if err != nil || id <= 0 || input.ExpectedVersion <= 0 {
				httpapi.Fail(ctx, 400, "INVALID", "请检查任务编号和版本")
				return
			}
		}
		err := conn.Transaction(func(conn *gorm.DB) error {
			if err := lockProject(conn); err != nil {
				return err
			}
			pid := project.Current(conn)
			var role string
			if err := conn.Raw("SELECT role FROM app.project_members WHERE project_id=? AND user_id=? FOR SHARE", pid, ctx.GetString("userID")).Scan(&role).Error; err != nil {
				return err
			}
			if role == "" || role == "Viewer" {
				return errPlanPermission
			}
			if input.Assignee != "" {
				var member string
				if err := conn.Raw(`SELECT m.role FROM app.project_members m JOIN app.users u ON u.id=m.user_id
				  WHERE m.project_id=? AND u.email=? AND m.role<>'Viewer' FOR SHARE OF m`, pid, input.Assignee).Scan(&member).Error; err != nil {
					return err
				}
				if member == "" {
					return errItem
				}
			}
			var source int
			if input.Code != "" {
				if err := conn.Raw("SELECT version FROM app.requirements WHERE project_id=? AND code=?", pid, input.Code).Scan(&source).Error; err != nil {
					return err
				}
				if source == 0 {
					return errSource
				}
				if input.ExpectedSourceVersion != nil && *input.ExpectedSourceVersion != source {
					return errSourceChanged
				}
			}
			if id == 0 {
				status = 201
				err := conn.Raw(`INSERT INTO app.tasks(project_id,title,status,priority,assignee,due_date,code,source_version)
 VALUES (?,?,?,?,(SELECT id FROM app.users WHERE email=?),NULLIF(?,'')::date,NULLIF(?,''),NULLIF(?,0)) RETURNING id`, project.Current(conn), input.Title, input.Status, input.Priority, input.Assignee, input.DueDate, input.Code, source).Scan(&id).Error
				if err != nil {
					return err
				}
			} else {
				// 仅在换绑需求时刷新来源版本，普通的看板拖动不能悄悄改变历史依据。
				result := conn.Exec(`UPDATE app.tasks SET issue_local_change=CASE WHEN issue_url IS NOT NULL AND status<>? THEN (issue_state IS NULL OR (issue_state='closed')<>(?='已完成')) ELSE issue_local_change END,
 title=?,status=?,priority=?,assignee=(SELECT id FROM app.users WHERE email=?),due_date=NULLIF(?,'')::date,
 source_version=CASE WHEN code IS DISTINCT FROM NULLIF(?,'') THEN NULLIF(?,0) ELSE source_version END,code=NULLIF(?,''),version=version+1
 WHERE project_id=? AND id=? AND version=?`, input.Status, input.Status, input.Title, input.Status, input.Priority, input.Assignee, input.DueDate, input.Code, source, input.Code, project.Current(conn), id, input.ExpectedVersion)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return errChanged
				}
			}
			if input.Iteration != nil || input.TargetRelease != nil {
				if err := conn.Exec("UPDATE app.tasks SET iteration=COALESCE(?,iteration),target_release=COALESCE(?,target_release) WHERE project_id=? AND id=?", input.Iteration, input.TargetRelease, project.Current(conn), id).Error; err != nil {
					return err
				}
			}
			if err := updateDependencies(conn, id, input.DependsOn); err != nil {
				return err
			}
			return linkIssue(conn, id, input.IssueURL)
		})
		if errors.Is(err, errChanged) {
			httpapi.Fail(ctx, 409, "TASK_CHANGED", err.Error())
			return
		}
		if !taskError(ctx, err) {
			ctx.JSON(status, gin.H{"id": id})
		}
	}
	api.POST("/tasks", save)
	api.PATCH("/tasks/:id", save)
}
