package project

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
	"traceplan/api/internal/platform/httpapi"
)

type Summary struct {
	Internal      bool   `json:"internal"`
	Inherited     bool   `json:"inherited"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Workspace     string `json:"workspace"`
	WorkspaceName string `json:"workspaceName"`
	Role          string `json:"role"`
}

func Register(directory *gin.RouterGroup, db *gorm.DB) {
	directory.GET("", func(ctx *gin.Context) {
		items := []Summary{}
		// 列表从成员表出发，空间名称和项目名称也只对成员可见。
		err := db.WithContext(ctx.Request.Context()).Raw(`SELECT 'P-'||p.number AS code,p.name,
            'W-'||w.number AS workspace,w.name AS workspace_name,m.role,p.internal_visible AS internal,m.inherited
            FROM app.project_access m JOIN app.projects p ON p.id=m.project_id
            JOIN app.workspaces w ON w.id=p.workspace_id WHERE m.user_id=? ORDER BY p.number`, ctx.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	})
	directory.POST("", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Name      string `json:"name"`
			Idea      string `json:"idea"`
			Workspace string `json:"workspace"`
			Internal  bool   `json:"internal"`
		}](ctx)
		if !ok {
			return
		}
		name := strings.TrimSpace(input.Name)
		if input.Internal && input.Workspace == "" {
			httpapi.Fail(ctx, 400, "INVALID", "仅团队项目可设置为内部可见")
			return
		}
		idea := strings.TrimSpace(input.Idea)
		if idea != "" && !httpapi.Valid(idea, 160) {
			httpapi.Fail(ctx, 400, "INVALID", "项目想法请控制在 160 字内")
			return
		}
		if !httpapi.Valid(name, 80) {
			httpapi.Fail(ctx, 400, "INVALID", "项目名需要 1 至 80 个字符")
			return
		}
		owner := ctx.GetString("userID")
		var item Summary
		// 团队内仅空间负责人和管理员可以创建项目。项目成员资格独立授予。
		result := db.WithContext(ctx.Request.Context()).Raw(`WITH destination AS (
            SELECT w.id FROM app.workspaces w WHERE (w.personal_owner=? AND ?='')
            OR ('W-'||w.number=? AND EXISTS(SELECT 1 FROM app.workspace_members m WHERE m.workspace_id=w.id
            AND m.user_id=? AND m.role IN ('Owner','Admin') FOR SHARE OF m))
        ),created AS (
            INSERT INTO app.projects(name,workspace_id,internal_visible) SELECT ?,id,? FROM destination
            RETURNING id,name,number,workspace_id,internal_visible
        ), granted AS (
            INSERT INTO app.project_members(project_id,user_id,role) SELECT id,?,'Owner' FROM created RETURNING project_id,role
        ), initial_interview AS (
            INSERT INTO app.private_interviews(project_id,user_id,version,answers)
            SELECT id,?,1,jsonb_build_object('goal',?::text) FROM created WHERE ?::text<>''
        ) SELECT 'P-'||p.number AS code,p.name,'W-'||w.number AS workspace,w.name AS workspace_name,m.role,p.internal_visible AS internal
          FROM created p JOIN granted m ON m.project_id=p.id JOIN app.workspaces w ON w.id=p.workspace_id`, owner, input.Workspace, input.Workspace, owner, name, input.Internal, owner, owner, idea, idea).Scan(&item)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(ctx, 409, "NO_WORKSPACE", "空间不存在或没有创建权限")
			return
		}
		ctx.JSON(201, item)
	})
}
