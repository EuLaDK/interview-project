package task

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

var (
	errPlanPermission = errors.New("规划权限已变化")
	errChanged        = errors.New("任务已更新，请重新打开任务")
	errBlocked        = errors.New("存在未完成的前置任务，请先完成前置任务或将后续任务退回待处理")
	errCycle          = errors.New("前置任务无效、重复或形成循环")
	errPlan           = errors.New("需求未确认、来源已变更或该版本已规划，请刷新看板")
	errItem           = errors.New("请检查任务名称和项目负责人")
	errSource         = errors.New("找不到来源需求")
	errSourceChanged  = errors.New("来源需求已更新，请核对版本后重新选择")
)

func taskError(c *gin.Context, err error) bool {
	switch err {
	case errPlanPermission:
		httpapi.Fail(c, 403, "FORBIDDEN", "当前角色无权操作任务")
	case errBlocked, errPlan, errSourceChanged, errIssueTaken:
		httpapi.Fail(c, 409, "TASK_CONFLICT", err.Error())
	case errCycle, errItem, errSource, errIssueURL:
		httpapi.Fail(c, 400, "INVALID", err.Error())
	default:
		return httpapi.DatabaseError(c, err)
	}
	return true
}

// 和需求发布共用项目锁，避免两个并发编辑各自检查通过，合起来却形成环。
func lockProject(tx *gorm.DB) error {
	return tx.Exec("SELECT id FROM app.projects WHERE id=? FOR UPDATE", project.Current(tx)).Error
}

func updateDependencies(tx *gorm.DB, id int64, ids []int64) error {
	pid := project.Current(tx)
	if ids != nil {
		if err := tx.Exec("DELETE FROM app.task_dependencies WHERE project_id=? AND task_id=?", pid, id).Error; err != nil {
			return err
		}
		if len(ids) > 0 {
			for _, v := range ids {
				if v == id {
					return errCycle
				}
			}
			result := tx.Exec(`INSERT INTO app.task_dependencies(project_id,task_id,prerequisite)
 SELECT project_id,?,id FROM app.tasks WHERE project_id=? AND id IN ?`, id, pid, ids)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != int64(len(ids)) {
				return errCycle
			}
			var cycle bool
			if err := tx.Raw(`WITH RECURSIVE upstream(id) AS (
 SELECT prerequisite FROM app.task_dependencies WHERE project_id=? AND task_id=?
 UNION SELECT d.prerequisite FROM app.task_dependencies d JOIN upstream u ON u.id=d.task_id WHERE d.project_id=?
 ) SELECT EXISTS(SELECT 1 FROM upstream WHERE id=?)`, pid, id, pid, id).Scan(&cycle).Error; err != nil {
				return err
			}
			if cycle {
				return errCycle
			}
		}
	}
	// 同时检查依赖两端，避免把已开始任务的前置项重新打开。
	var blocked bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM app.task_dependencies d
 JOIN app.tasks t ON t.project_id=d.project_id AND t.id=d.task_id
 JOIN app.tasks p ON p.project_id=d.project_id AND p.id=d.prerequisite
 WHERE d.project_id=? AND (d.task_id=? OR d.prerequisite=?) AND t.status<>'待处理' AND p.status<>'已完成')`, pid, id, id).Scan(&blocked).Error; err != nil {
		return err
	}
	if blocked {
		return errBlocked
	}
	return nil
}

type plannedTask struct{ Title, Assignee string }
type plan struct {
	Iteration, TargetRelease   string
	Code                       string
	SourceVersion, RootVersion int
	RootID                     int64
	Implementation             plannedTask
	Checks                     []plannedTask
}

func registerPlan(api *gin.RouterGroup, db *gorm.DB) {
	api.POST("/task-plans/preview", suggestPlan(db))
	api.POST("/task-plans", func(c *gin.Context) {
		if !permission.CanApprove(c.GetString("role")) {
			httpapi.Fail(c, 403, "FORBIDDEN", "仅项目负责人和管理员可确认规划")
			return
		}
		p, ok := httpapi.Bind[plan](c)
		if !ok {
			return
		}
		if len(p.Checks) == 0 || p.RootID < 0 {
			taskError(c, errItem)
			return
		}
		created := len(p.Checks)
		if p.RootID == 0 {
			created++
		}
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := lockProject(tx); err != nil {
				return err
			}
			// 确认时重新锁定操作者的成员行，防止预览期间管理员被降权后继续写入。
			var role string
			if err := tx.Raw("SELECT role FROM app.project_members WHERE project_id=? AND user_id=? FOR SHARE", project.Current(tx), c.GetString("userID")).Scan(&role).Error; err != nil {
				return err
			}
			if !permission.CanApprove(role) {
				return errPlanPermission
			}
			return p.apply(tx)
		})
		if errors.Is(err, errPlanPermission) {
			httpapi.Fail(c, 403, "FORBIDDEN", "规划权限已变化")
			return
		}
		if !taskError(c, err) {
			c.JSON(201, gin.H{"rootId": p.RootID, "created": created})
		}
	})
}

func (p *plan) apply(tx *gorm.DB) error {
	p.Iteration = strings.TrimSpace(p.Iteration)
	p.TargetRelease = strings.TrimSpace(p.TargetRelease)
	if (p.Iteration != "" && !httpapi.Valid(p.Iteration, 64)) || (p.TargetRelease != "" && !httpapi.Valid(p.TargetRelease, 64)) {
		return errItem
	}
	pid := project.Current(tx)
	var valid bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM app.requirements WHERE project_id=? AND code=? AND version=? AND status='CONFIRMED')`, pid, p.Code, p.SourceVersion).Scan(&valid).Error; err != nil {
		return err
	}
	if !valid {
		return errPlan
	}
	create := func(item plannedTask) (int64, error) {
		if !httpapi.Valid(item.Title, 160) {
			return 0, errItem
		}
		var id int64
		result := tx.Raw(`INSERT INTO app.tasks(project_id,code,source_version,title,status,assignee,iteration,target_release)
 SELECT ?,?,?,?,'待处理',u.id,?,? FROM (SELECT 1) seed LEFT JOIN app.users u ON u.email=?
 WHERE ?='' OR EXISTS(SELECT 1 FROM app.project_members m WHERE m.project_id=? AND m.user_id=u.id AND m.role<>'Viewer') RETURNING id`, pid, p.Code, p.SourceVersion, strings.TrimSpace(item.Title), p.Iteration, p.TargetRelease, item.Assignee, item.Assignee, pid).Scan(&id)
		if result.Error != nil {
			return 0, result.Error
		}
		if id == 0 {
			return 0, errItem
		}
		return id, nil
	}
	if p.RootID == 0 {
		id, err := create(p.Implementation)
		if err != nil {
			return err
		}
		p.RootID = id
	} else {
		if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM app.tasks WHERE project_id=? AND id=? AND version=? AND code=? AND source_version=?)`, pid, p.RootID, p.RootVersion, p.Code, p.SourceVersion).Scan(&valid).Error; err != nil {
			return err
		}
		if !valid {
			return errPlan
		}
	}
	result := tx.Exec("INSERT INTO app.task_plans(project_id,code,source_version,root_id) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", pid, p.Code, p.SourceVersion, p.RootID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errPlan
	}
	for _, item := range p.Checks {
		id, err := create(item)
		if err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO app.task_dependencies(project_id,task_id,prerequisite) VALUES(?,?,?)", pid, id, p.RootID).Error; err != nil {
			return err
		}
	}
	return nil
}
