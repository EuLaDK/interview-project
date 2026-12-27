package task

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type planningInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Criteria    []string `json:"criteria" gorm:"column:acceptance_criteria;serializer:json"`
}

type checkSuggestion struct {
	Index *int   `json:"index"`
	Title string `json:"title"`
}

type breakdown struct {
	Implementation string            `json:"implementation"`
	Checks         []checkSuggestion `json:"checks"`
}

// 只采纳逐条对应验收标准的标题。来源、依赖和负责人都由 Go 确定。
func (items breakdown) valid(count int) bool {
	if !httpapi.Valid(items.Implementation, 160) || len(items.Checks) != max(1, count) {
		return false
	}
	for index, item := range items.Checks {
		if item.Index == nil || *item.Index != index || !httpapi.Valid(item.Title, 160) {
			return false
		}
	}
	return true
}

type workload struct {
	Email string
	Open  int
}

type proposedTask struct {
	Title    string `json:"title"`
	Assignee string `json:"assignee"`
	Open     int    `json:"open"`
}

// 每建议一项就计入本轮负载，避免同一人因为最初任务少而被一次分配全部工作。
func assign(people []workload, title string) proposedTask {
	if len(people) == 0 {
		return proposedTask{Title: title}
	}
	next := &people[0]
	for index := range people {
		if people[index].Open < next.Open {
			next = &people[index]
		}
	}
	task := proposedTask{Title: title, Assignee: next.Email, Open: next.Open}
	next.Open++
	return task
}

func suggestPlan(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !permission.CanApprove(ctx.GetString("role")) {
			httpapi.Fail(ctx, 403, "FORBIDDEN", "仅项目负责人和管理员可预览规划")
			return
		}
		input, ok := httpapi.Bind[struct {
			Code          string
			SourceVersion int
			RootID        int64
			RootVersion   int
		}](ctx)
		if !ok {
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		pid := project.Current(conn)
		var source planningInput
		row := conn.Raw(`SELECT title,description,acceptance_criteria FROM app.requirements r
          WHERE r.project_id=? AND r.code=? AND r.version=? AND r.status='CONFIRMED'
          AND NOT EXISTS(SELECT 1 FROM app.task_plans p WHERE p.project_id=r.project_id AND p.code=r.code AND p.source_version=r.version)
          AND (?=0 OR EXISTS(SELECT 1 FROM app.tasks t WHERE t.project_id=r.project_id AND t.code=r.code AND t.source_version=r.version AND t.id=? AND t.version=?))`, pid, input.Code, input.SourceVersion, input.RootID, input.RootID, input.RootVersion).Scan(&source)
		if httpapi.DatabaseError(ctx, row.Error) {
			return
		}
		if row.RowsAffected == 0 {
			taskError(ctx, errPlan)
			return
		}
		var result breakdown
		if err := aiclient.Post(conn, "planning", source, &result); err != nil || !result.valid(len(source.Criteria)) {
			httpapi.Fail(ctx, 502, "PLAN_UNAVAILABLE", "暂时无法获得拆分建议，可继续手动规划")
			return
		}
		// 成员身份和待办量只在本项目中查询，Python 不接收人员名单。
		var people []workload
		err := conn.Raw(`SELECT u.email,count(t.id) AS open FROM app.project_members m JOIN app.users u ON u.id=m.user_id
          LEFT JOIN app.tasks t ON t.project_id=m.project_id AND t.assignee=m.user_id AND t.status<>'已完成'
          WHERE m.project_id=? AND m.role<>'Viewer' GROUP BY u.email ORDER BY u.email`, pid).Scan(&people).Error
		if httpapi.DatabaseError(ctx, err) {
			return
		}
		var implementation *proposedTask
		if input.RootID == 0 {
			task := assign(people, result.Implementation)
			implementation = &task
		}
		checks := make([]proposedTask, len(result.Checks))
		for index, item := range result.Checks {
			checks[index] = assign(people, item.Title)
		}
		ctx.JSON(200, gin.H{"implementation": implementation, "checks": checks})
	}
}
