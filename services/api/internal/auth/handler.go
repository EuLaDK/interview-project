package auth

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"net/mail"
	"strings"
	"traceplan/api/internal/platform/httpapi"
)

const CookieName = "traceplan_session"

func Register(router *gin.Engine, db *gorm.DB, transport http.RoundTripper) {
	api := router.Group("/api/v1/auth")
	registerGithub(api, db, loginConfig(transport))
	handle := func(action func(*gorm.DB, string, string) (string, error)) gin.HandlerFunc {
		return func(ctx *gin.Context) {
			input, ok := httpapi.Bind[struct{ Email, Password string }](ctx)
			if !ok {
				return
			}
			email := strings.ToLower(strings.TrimSpace(input.Email))
			address, err := mail.ParseAddress(email)
			if err != nil || address.Address != email || strings.HasSuffix(email, "@github.invalid") || len(email) > 254 || len(input.Password) < 8 || len(input.Password) > 72 {
				httpapi.Fail(ctx, 400, "INVALID", "请填写有效邮箱及 8 至 72 字节密码")
				return
			}
			conn := db.WithContext(ctx.Request.Context())
			id, err := action(conn, email, input.Password)
			if err == ErrDuplicate {
				httpapi.Fail(ctx, 409, "DUPLICATE", "该邮箱已经注册")
				return
			}
			if err == ErrLogin {
				httpapi.Fail(ctx, 401, "LOGIN_FAILED", "邮箱或密码错误")
				return
			}
			if httpapi.DatabaseError(ctx, err) {
				return
			}
			token, err := createSession(conn, id)
			if httpapi.DatabaseError(ctx, err) {
				return
			}
			// HttpOnly 禁止页面脚本读取令牌，Strict 限制跨站请求携带登录凭据。
			ctx.SetSameSite(http.SameSiteStrictMode)
			ctx.SetCookie(CookieName, token, 43200, "/", "", ctx.Request.TLS != nil, true)
			ctx.JSON(200, gin.H{"ok": true})
		}
	}
	api.POST("/register", handle(register))
	api.POST("/login", handle(login))
	api.POST("/logout", func(ctx *gin.Context) {
		token, _ := ctx.Cookie(CookieName)
		if httpapi.DatabaseError(ctx, db.WithContext(ctx.Request.Context()).Exec("DELETE FROM app.sessions WHERE token_hash=?", Digest(token)).Error) {
			return
		}
		ctx.SetCookie(CookieName, "", -1, "/", "", false, true)
		ctx.JSON(200, gin.H{"ok": true})
	})
}
