package project

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
	"traceplan/api/internal/platform/httpapi"
)

type Summary struct {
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
            'W-'||w.number AS workspace,w.name AS workspace_name,m.role
            FROM app.project_members m JOIN app.projects p ON p.id=m.project_id
            JOIN app.workspaces w ON w.id=p.workspace_id WHERE m.user_id=? ORDER BY p.number`, ctx.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	})
	directory.POST("", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Name string `json:"name"`
			Idea string `json:"idea"`
		}](ctx)
		if !ok {
			return
		}
		name := strings.TrimSpace(input.Name)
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
		// 创建和授予 Owner 在同一条 SQL 里完成。个人空间从登录身份取得，客户端不能指定别人的空间。
		result := db.WithContext(ctx.Request.Context()).Raw(`WITH created AS (
            INSERT INTO app.projects(name,workspace_id) SELECT ?,id FROM app.workspaces WHERE personal_owner=?
            RETURNING id,name,number,workspace_id
        ), granted AS (
            INSERT INTO app.project_members(project_id,user_id,role) SELECT id,?,'Owner' FROM created RETURNING project_id,role
        ), initial_interview AS (
            INSERT INTO app.private_interviews(project_id,user_id,version,answers)
            SELECT id,?,1,jsonb_build_object('goal',?::text) FROM created WHERE ?::text<>''
        ) SELECT 'P-'||p.number AS code,p.name,'W-'||w.number AS workspace,w.name AS workspace_name,m.role
          FROM created p JOIN granted m ON m.project_id=p.id JOIN app.workspaces w ON w.id=p.workspace_id`, name, owner, owner, owner, idea, idea).Scan(&item)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(ctx, 409, "NO_WORKSPACE", "找不到个人空间")
			return
		}
		ctx.JSON(201, item)
	})
}
