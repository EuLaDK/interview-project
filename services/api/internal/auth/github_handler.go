package auth

import (
	"crypto/rand"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"traceplan/api/internal/platform/httpapi"
)

const challengeCookie = "traceplan_github"
const loginPath = "/api/v1/auth/github"

func registerGithub(api *gin.RouterGroup, db *gorm.DB, g githubLogin) {
	secure := strings.HasPrefix(g.callback, "https://")
	group := api.Group("/github", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
	})
	group.GET("/status", func(c *gin.Context) {
		pending, _ := c.Cookie(challengeCookie)
		var binding bool
		if pending != "" && httpapi.DatabaseError(c, db.WithContext(c.Request.Context()).Raw(`SELECT EXISTS(SELECT 1 FROM app.login_challenges WHERE token_hash=? AND github_id IS NOT NULL AND expires_at>clock_timestamp())`, Digest(pending)).Scan(&binding).Error) {
			return
		}
		c.JSON(200, gin.H{"enabled": g.enabled(), "binding": binding})
	})
	group.GET("/start", func(c *gin.Context) {
		if !g.enabled() {
			httpapi.Fail(c, 503, "DISABLED", "尚未配置 GitHub 登录")
			return
		}
		state, verifier := rand.Text(), verifierToken()
		err := db.WithContext(c.Request.Context()).Exec(`WITH expired AS (DELETE FROM app.login_challenges WHERE expires_at<=clock_timestamp())
   INSERT INTO app.login_challenges(token_hash,state_hash) VALUES(?,?)`, Digest(verifier), Digest(state)).Error
		if httpapi.DatabaseError(c, err) {
			return
		}
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie(challengeCookie, verifier, 600, loginPath, "", secure, true)
		c.Redirect(302, g.authorize(state, verifier))
	})
	group.GET("/callback", func(c *gin.Context) {
		fail := func() { c.Redirect(303, "/login?github=failed") }
		verifier, _ := c.Cookie(challengeCookie)
		state, code := c.Query("state"), c.Query("code")
		if !g.enabled() || verifier == "" || state == "" || code == "" || len(code) > 512 {
			fail()
			return
		}
		conn := db.WithContext(c.Request.Context())
		result := conn.Exec("DELETE FROM app.login_challenges WHERE token_hash=? AND state_hash=? AND expires_at>clock_timestamp()", Digest(verifier), Digest(state))
		if result.Error != nil || result.RowsAffected != 1 {
			fail()
			return
		}
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie(challengeCookie, "", -1, loginPath, "", secure, true)
		gid, email, err := g.identity(c.Request.Context(), code, verifier)
		if err != nil {
			fail()
			return
		}
		var session, pending string
		err = conn.Transaction(func(tx *gorm.DB) error {
			var id string
			if err := tx.Raw("SELECT user_id FROM app.github_identities WHERE github_id=?", gid).Scan(&id).Error; err != nil {
				return err
			}
			if id == "" {
				missing := email == ""
				if missing {
					email = "pending-" + strings.ToLower(rand.Text()) + "@github.invalid"
				}
				res := tx.Raw(`INSERT INTO app.users(email,password_hash) VALUES(?,'!') ON CONFLICT DO NOTHING RETURNING id`, email).Scan(&id)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected == 0 {
					pending = rand.Text()
					return tx.Exec("INSERT INTO app.login_challenges(token_hash,github_id,email) VALUES(?,?,?)", Digest(pending), gid, email).Error
				}
				if err := tx.Exec("INSERT INTO app.github_identities(github_id,user_id,needs_email) VALUES(?,?,?)", gid, id, missing).Error; err != nil {
					return err
				}
				if err := tx.Exec("INSERT INTO app.workspaces(name,personal_owner) VALUES ('个人空间',?)", id).Error; err != nil {
					return err
				}
			} else if email != "" {
				// 首次缺少邮箱时只认稳定的 GitHub 编号。后来出现同名账号也不能自动合并。
				if err := tx.Exec(`WITH filled AS (
					UPDATE app.users u SET email=? FROM app.github_identities g
					WHERE u.id=? AND g.user_id=u.id AND g.needs_email
					AND NOT EXISTS(SELECT 1 FROM app.users other WHERE other.email=?)
					RETURNING u.id
				) UPDATE app.github_identities g SET needs_email=false FROM filled f WHERE g.user_id=f.id`, email, id, email).Error; err != nil {
					return err
				}
			}
			var err error
			session, err = createSession(tx, id)
			return err
		})
		if err != nil {
			fail()
			return
		}
		if pending != "" {
			c.SetCookie(challengeCookie, pending, 600, loginPath, "", secure, true)
			c.Redirect(303, "/login?github=bind")
			return
		}
		c.SetCookie(CookieName, session, 43200, "/", "", secure, true)
		c.Redirect(303, "/projects")
	})
	group.POST("/bind", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct{ Email, Password string }](c)
		if !ok {
			return
		}
		pending, _ := c.Cookie(challengeCookie)
		email := strings.ToLower(strings.TrimSpace(input.Email))
		var session string
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if !g.enabled() || pending == "" || len(input.Password) > 72 {
				return ErrLogin
			}
			id, err := login(tx, email, input.Password)
			if err != nil {
				return err
			}
			res := tx.Exec(`WITH consumed AS (DELETE FROM app.login_challenges WHERE token_hash=? AND email=? AND expires_at>clock_timestamp() RETURNING github_id)
    INSERT INTO app.github_identities(github_id,user_id) SELECT github_id,? FROM consumed ON CONFLICT DO NOTHING`, Digest(pending), email, id)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrLogin
			}
			session, err = createSession(tx, id)
			return err
		})
		if err == ErrLogin {
			httpapi.Fail(c, 401, "BIND_FAILED", "原账号验证失败、授权过期或账号已绑定")
			return
		}
		if httpapi.DatabaseError(c, err) {
			return
		}
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie(challengeCookie, "", -1, loginPath, "", secure, true)
		c.SetCookie(CookieName, session, 43200, "/", "", secure, true)
		c.JSON(200, gin.H{"ok": true})
	})
}
