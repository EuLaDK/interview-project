package middleware

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
	"traceplan/api/internal/auth"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func Session(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		token, _ := ctx.Cookie(auth.CookieName)
		var user struct{ ID, Email, Role, Project string }
		// 每次请求都重新查成员关系。令牌只代表身份，移除成员后旧令牌也读不到项目。
		result := db.WithContext(ctx.Request.Context()).Raw(`SELECT u.id,u.email,m.role,p.id AS project FROM app.sessions s
 JOIN app.users u ON s.user_id=u.id LEFT JOIN app.projects p ON 'P-'||p.number=?
 LEFT JOIN app.project_access m ON m.user_id=u.id AND m.project_id=p.id
 WHERE s.token_hash=? AND s.expires_at>now()`, ctx.Param("project"), auth.Digest(token)).Scan(&user)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected == 0 {
			httpapi.Fail(ctx, 401, "UNAUTHENTICATED", "请先登录")
			return
		}
		ctx.Set("userID", user.ID)
		ctx.Set("email", user.Email)
		switch ctx.FullPath() {
		case "/api/v1/projects", "/api/v1/inbox", "/api/v1/model-keys", "/api/v1/workspaces",
			"/api/v1/workspaces/:workspace/members", "/api/v1/workspaces/:workspace/unmanaged", "/api/v1/workspaces/:workspace/key-grants",
			"/api/v1/workspaces/:workspace/model-policy", "/api/v1/workspaces/:workspace/model-policy/history":
			ctx.Next()
			return
		}
		if user.Role == "" {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "当前账号暂无项目权限，请联系负责人添加注册邮箱。")
			return
		}
		route := ctx.FullPath()
		manageMembers := strings.HasSuffix(route, "/members")
		decide := strings.HasSuffix(route, "/answers")
		// 审批事务区分读取本人已有回执和首次执行。新审批仍须在持有成员锁时验证管理权限。
		const group = "/api/v1/projects/:project/analyses/:report/groups/:group/"
		receipt := route == group+"approve" || route == group+"reject"
		write := ctx.Request.Method != "GET" && !(ctx.Request.Method == "POST" && (route == "/api/v1/projects/:project/search" || receipt))
		if (manageMembers && user.Role != "Owner") || (write && user.Role == "Viewer") || (decide && !permission.CanApprove(user.Role)) {
			httpapi.Fail(ctx, 403, "FORBIDDEN", "当前角色无权执行此操作")
			return
		}
		ctx.Request = ctx.Request.WithContext(project.WithID(ctx.Request.Context(), user.Project))
		ctx.Set("role", user.Role)
		ctx.Next()
	}
}
