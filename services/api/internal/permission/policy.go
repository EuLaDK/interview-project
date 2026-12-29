package permission

import (
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
	"time"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func CanApprove(role string) bool { return role == "Owner" || role == "Admin" }

func Register(api *gin.RouterGroup, db *gorm.DB) {
	api.PUT("/owner", transferOwner(db))
	api.PUT("/visibility", func(c *gin.Context) {
		if c.GetString("role") != "Owner" {
			httpapi.Fail(c, 403, "FORBIDDEN", "仅项目负责人可调整可见范围")
			return
		}
		input, ok := httpapi.Bind[struct {
			Internal        *bool
			ExpectedVersion int64
		}](c)
		if !ok {
			return
		}
		if input.Internal == nil || input.ExpectedVersion < 1 {
			httpapi.Fail(c, 400, "INVALID", "请选择可见范围并确认版本")
			return
		}
		tx := db.WithContext(c.Request.Context())
		uid := c.GetString("userID")
		result := tx.Exec(`WITH authorized AS (
		 SELECT p.id FROM app.projects p JOIN app.project_members m ON m.project_id=p.id
		 WHERE p.id=? AND m.role='Owner' AND m.user_id=? AND p.visibility_version=? AND p.internal_visible<>?
		 AND (NOT ? OR EXISTS(SELECT 1 FROM app.workspace_members w WHERE w.workspace_id=p.workspace_id AND w.user_id=m.user_id FOR SHARE OF w))
		 FOR UPDATE OF p FOR SHARE OF m
		), changed AS (
		 UPDATE app.projects p SET internal_visible=?,visibility_version=visibility_version+1 FROM authorized a
		 WHERE p.id=a.id RETURNING p.id,p.visibility_version,p.internal_visible
		) INSERT INTO app.project_visibility_changes(project_id,version,actor,internal_visible)
		 SELECT id,visibility_version,?,internal_visible FROM changed`, project.Current(tx), uid, input.ExpectedVersion, *input.Internal, *input.Internal, *input.Internal, uid)
		if httpapi.DatabaseError(c, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(c, 409, "CHANGED", "可见范围或团队权限已变更，请重新核对")
			return
		}
		c.JSON(200, gin.H{"version": input.ExpectedVersion + 1})
	})
	api.GET("/visibility/history", func(ctx *gin.Context) {
		if ctx.GetString("role") != "Owner" {
			httpapi.Fail(ctx, 403, "FORBIDDEN", "仅负责人可查看可见范围记录")
			return
		}
		tx := db.WithContext(ctx.Request.Context())
		items := []struct {
			Version   int64     `json:"version"`
			Actor     string    `json:"actor"`
			Internal  bool      `json:"internal"`
			ChangedAt time.Time `json:"changedAt"`
		}{}
		err := tx.Raw(`SELECT h.version,a.email AS actor,h.internal_visible AS internal,h.changed_at
			FROM app.project_visibility_changes h JOIN app.users a ON h.actor=a.id
			JOIN app.project_members m ON m.project_id=h.project_id AND m.user_id=? AND m.role='Owner'
			WHERE h.project_id=? ORDER BY h.version DESC LIMIT 50`, ctx.GetString("userID"), project.Current(tx)).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, gin.H{"items": items})
		}
	})
	api.GET("/members/history", func(ctx *gin.Context) {
		if ctx.GetString("role") != "Owner" {
			httpapi.Fail(ctx, 403, "FORBIDDEN", "仅负责人可查看权限记录")
			return
		}
		tx := db.WithContext(ctx.Request.Context())
		var items []struct {
			Version   int64     `json:"version"`
			Actor     string    `json:"actor"`
			Subject   string    `json:"subject"`
			OldRole   string    `json:"oldRole"`
			NewRole   string    `json:"newRole"`
			ChangedAt time.Time `json:"changedAt"`
			Successor string    `json:"successor,omitempty"`
			HandedOff int64     `json:"handedOff"`
		}
		err := tx.Raw(`SELECT h.version,a.email AS actor,s.email AS subject,h.old_role,h.new_role,h.changed_at,h.handed_off,d.email AS successor
			FROM app.member_changes h JOIN app.users a ON h.actor=a.id JOIN app.users s ON h.subject=s.id
			LEFT JOIN app.users d ON h.successor=d.id
			JOIN app.project_members m ON m.project_id=h.project_id AND m.user_id=? AND m.role='Owner'
			WHERE h.project_id=? ORDER BY h.version DESC LIMIT 50`, ctx.GetString("userID"), project.Current(tx)).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, gin.H{"items": items})
		}
	})
	api.GET("/members", func(ctx *gin.Context) {
		members := []struct {
			Eligible bool   `json:"eligible"`
			Email    string `json:"email"`
			Role     string `json:"role"`
			Version  int64  `json:"version"`
		}{}
		err := db.WithContext(ctx.Request.Context()).Raw(`SELECT u.email,m.role,p.member_version AS version,
			m.role<>'Owner' AND EXISTS(SELECT 1 FROM app.workspace_members w WHERE w.workspace_id=p.workspace_id AND w.user_id=u.id) AS eligible
			FROM app.users u JOIN app.project_members m ON u.id=m.user_id JOIN app.projects p ON p.id=m.project_id
			WHERE m.project_id=? AND EXISTS(SELECT 1 FROM app.project_members a WHERE a.project_id=p.id AND a.user_id=? AND a.role='Owner')
			ORDER BY u.email`, project.Current(db.WithContext(ctx.Request.Context())), ctx.GetString("userID")).Scan(&members).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, members)
		}
	})
	api.POST("/members", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Email, Role     string
			ExpectedVersion *int64
			Successor       string
			Tasks           []struct {
				ID      int64
				Version int
			}
		}](ctx)
		if !ok {
			return
		}
		email := strings.ToLower(strings.TrimSpace(input.Email))
		conn := db.WithContext(ctx.Request.Context())
		if input.Role != "Admin" && input.Role != "Member" && input.Role != "Viewer" && input.Role != "Remove" {
			httpapi.Fail(ctx, 400, "INVALID", "角色无效")
			return
		}
		pid, actor := project.Current(conn), ctx.GetString("userID")
		var version int64
		conflict := errors.New("成员或权限已变化，请核对最新列表")
		err := conn.Transaction(func(tx *gorm.DB) error {
			if err := tx.Raw(`SELECT p.member_version FROM app.projects p JOIN app.project_members m ON m.project_id=p.id
			WHERE p.id=? AND m.user_id=? AND m.role='Owner' FOR UPDATE OF p FOR SHARE OF m`, pid, actor).Scan(&version).Error; err != nil {
				return err
			}
			if version == 0 || (input.ExpectedVersion != nil && version != *input.ExpectedVersion) {
				return conflict
			}
			var target struct{ ID, Role string }
			if err := tx.Raw("SELECT u.id,m.role FROM app.users u LEFT JOIN app.project_members m ON m.user_id=u.id AND m.project_id=? WHERE u.email=?", pid, email).Scan(&target).Error; err != nil {
				return err
			}
			if target.ID == "" || target.Role == "Owner" || (input.Role == "Remove" && target.Role == "") {
				return gorm.ErrRecordNotFound
			}
			if target.Role == input.Role {
				return nil
			}
			var successor *string
			var handedOff int64
			if input.Role == "Remove" {
				if input.Successor != "" {
					var uid string
					if err := tx.Raw(`SELECT u.id FROM app.users u JOIN app.project_members m ON m.user_id=u.id WHERE m.project_id=? AND u.email=? AND u.id<>? AND m.role<>'Viewer' FOR SHARE OF m`, pid, input.Successor, target.ID).Scan(&uid).Error; err != nil {
						return err
					}
					if uid == "" {
						return conflict
					}
					successor = &uid
				}
				if input.ExpectedVersion != nil {
					var tasks []struct {
						ID      int64
						Version int
					}
					if err := tx.Raw("SELECT id,version FROM app.tasks WHERE project_id=? AND assignee=? AND status<>'已完成' ORDER BY id FOR UPDATE", pid, target.ID).Scan(&tasks).Error; err != nil {
						return err
					}
					if len(tasks) != len(input.Tasks) {
						return conflict
					}
					for i, t := range tasks {
						if input.Tasks[i] != t {
							return conflict
						}
					}
				}
				result := tx.Exec("UPDATE app.tasks SET assignee=?,version=version+1 WHERE project_id=? AND assignee=? AND status<>'已完成'", successor, pid, target.ID)
				if result.Error != nil {
					return result.Error
				}
				handedOff = result.RowsAffected
				if err := tx.Exec("DELETE FROM app.project_members WHERE project_id=? AND user_id=?", pid, target.ID).Error; err != nil {
					return err
				}
			} else if err := tx.Exec("INSERT INTO app.project_members(project_id,user_id,role) VALUES(?,?,?) ON CONFLICT(project_id,user_id) DO UPDATE SET role=excluded.role", pid, target.ID, input.Role).Error; err != nil {
				return err
			}
			// 降权后解除未完成的指派。以后重新加入也不会自动接回旧待办。
			if target.Role == "Admin" && !CanApprove(input.Role) {
				if err := tx.Exec(`UPDATE app.analyses SET report=jsonb_set(
					(report-'reviewer')||jsonb_build_object(
					 'version',(report->>'version')::int+1,
					 'assignments',coalesce(report->'assignments','[]'::jsonb)||jsonb_build_array(
					   jsonb_build_object('by',?::text,'to','','at',clock_timestamp()))),
					'{groups,0,version}',to_jsonb((report#>>'{groups,0,version}')::int+1))
					WHERE project_id=? AND report->>'reviewer'=? AND report->>'status' IN ('READY','WAITING')`, ctx.GetString("email"), pid, email).Error; err != nil {
					return err
				}
			}
			version++
			if err := tx.Exec("UPDATE app.projects SET member_version=? WHERE id=?", version, pid).Error; err != nil {
				return err
			}
			return tx.Exec("INSERT INTO app.member_changes(project_id,version,actor,subject,old_role,new_role,successor,handed_off) VALUES(?,?,?,?,?,?,?,?)", pid, version, actor, target.ID, target.Role, input.Role, successor, handedOff).Error
		})
		if err == conflict {
			httpapi.Fail(ctx, 409, "MEMBERS_CHANGED", err.Error())
			return
		}
		if err == gorm.ErrRecordNotFound {
			httpapi.Fail(ctx, 400, "INVALID", "请检查账号是否已注册，负责人不能修改自己的角色。")
			return
		}
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, gin.H{"ok": true, "version": version})
		}
	})
}
