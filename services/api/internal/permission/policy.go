package permission

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func CanApprove(role string) bool { return role == "Owner" || role == "Admin" }

func Register(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("/members", func(ctx *gin.Context) {
		members := []struct {
			Email string `json:"email"`
			Role  string `json:"role"`
		}{}
		err := db.WithContext(ctx.Request.Context()).Raw("SELECT u.email,m.role FROM app.users u JOIN app.project_members m ON u.id=m.user_id WHERE m.project_id=? ORDER BY u.email", project.Current(db.WithContext(ctx.Request.Context()))).Scan(&members).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, members)
		}
	})
	api.POST("/members", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct{ Email, Role string }](ctx)
		if !ok {
			return
		}
		email := strings.ToLower(strings.TrimSpace(input.Email))
		conn := db.WithContext(ctx.Request.Context())
		var result *gorm.DB
		switch input.Role {
		case "Admin", "Member", "Viewer":
			result = conn.Exec(`INSERT INTO app.project_members AS members(project_id,user_id,role)
 SELECT ?,id,? FROM app.users WHERE email=? ON CONFLICT (project_id,user_id) DO UPDATE SET role=excluded.role WHERE members.role<>'Owner'`, project.Current(conn), input.Role, email)
		case "Remove":
			result = conn.Exec("DELETE FROM app.project_members WHERE project_id=? AND user_id=(SELECT id FROM app.users WHERE email=?) AND role<>'Owner'", project.Current(conn), email)
		default:
			httpapi.Fail(ctx, 400, "INVALID", "角色无效")
			return
		}
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected == 0 {
			httpapi.Fail(ctx, 400, "INVALID", "请检查账号是否已注册，负责人不能修改自己的角色。")
			return
		}
		ctx.JSON(200, gin.H{"ok": true})
	})
}
