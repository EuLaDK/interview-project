package workspace

import (
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
	"traceplan/api/internal/platform/httpapi"
)

type Team struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Version int64  `json:"version"`
}

func RegisterTeams(api *gin.RouterGroup, db *gorm.DB) {
	registerRecovery(api, db)
	registerModelPolicy(api, db)
	registerGrants(api, db)
	api.GET("", func(c *gin.Context) {
		teams := []Team{}
		err := db.WithContext(c.Request.Context()).Raw(`SELECT 'W-'||w.number AS code,w.name,m.role,w.member_version AS version FROM app.workspaces w
 JOIN app.workspace_members m ON m.workspace_id=w.id WHERE m.user_id=? ORDER BY w.number`, c.GetString("userID")).Scan(&teams).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, teams)
		}
	})
	api.POST("", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct{ Name string }](c)
		if !ok {
			return
		}
		name := strings.TrimSpace(input.Name)
		if !httpapi.Valid(name, 80) {
			httpapi.Fail(c, 400, "INVALID", "请填写 80 字内的团队名")
			return
		}
		var team Team
		err := db.WithContext(c.Request.Context()).Raw(`WITH created AS (INSERT INTO app.workspaces(name) VALUES(?) RETURNING id,number,name,member_version),
 granted AS (INSERT INTO app.workspace_members(workspace_id,user_id,role) SELECT id,?,'Owner' FROM created RETURNING role)
 SELECT 'W-'||number AS code,name,member_version AS version,role FROM created CROSS JOIN granted`, name, c.GetString("userID")).Scan(&team).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(201, team)
		}
	})
	api.GET("/:workspace/members", func(c *gin.Context) {
		var items []struct {
			Email   string `json:"email"`
			Role    string `json:"role"`
			Version int64  `json:"version"`
		}
		err := db.WithContext(c.Request.Context()).Raw(`SELECT u.email,m.role,w.member_version AS version FROM app.workspaces w
 JOIN app.workspace_members a ON a.workspace_id=w.id AND a.user_id=? AND a.role IN ('Owner','Admin')
 JOIN app.workspace_members m ON m.workspace_id=w.id JOIN app.users u ON u.id=m.user_id
 WHERE 'W-'||w.number=? ORDER BY u.email`, c.GetString("userID"), c.Param("workspace")).Scan(&items).Error
		if httpapi.DatabaseError(c, err) {
			return
		}
		if len(items) == 0 {
			httpapi.Fail(c, 404, "NOT_FOUND", "空间不可见或无权管理")
			return
		}
		c.JSON(200, items)
	})
	api.POST("/:workspace/members", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Email, Role     string
			ExpectedVersion int64
		}](c)
		if !ok {
			return
		}
		if input.Role != "Admin" && input.Role != "Member" && input.Role != "Remove" {
			httpapi.Fail(c, 400, "INVALID", "请选择团队角色")
			return
		}
		conflict := errors.New("团队成员已变化，请重新核对")
		denied := errors.New("仅空间负责人可以管理管理员，不能修改负责人")
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			var w struct {
				ID, Role string
				Version  int64
			}
			if err := tx.Raw(`SELECT w.id,m.role,w.member_version AS version FROM app.workspaces w JOIN app.workspace_members m ON m.workspace_id=w.id WHERE 'W-'||w.number=? AND m.user_id=? AND m.role IN ('Admin','Owner') FOR UPDATE OF w,m`, c.Param("workspace"), c.GetString("userID")).Scan(&w).Error; err != nil {
				return err
			}
			if w.ID == "" {
				return gorm.ErrRecordNotFound
			}
			if input.ExpectedVersion != w.Version {
				return conflict
			}
			var member struct{ ID, Role string }
			if err := tx.Raw("SELECT u.id,m.role FROM app.users u LEFT JOIN app.workspace_members m ON m.user_id=u.id AND m.workspace_id=? WHERE u.email=?", w.ID, strings.ToLower(strings.TrimSpace(input.Email))).Scan(&member).Error; err != nil {
				return err
			}
			if member.ID == "" || input.Role == "Remove" && member.Role == "" {
				return gorm.ErrRecordNotFound
			}
			if member.Role == "Owner" || w.Role != "Owner" && (input.Role == "Admin" || member.Role == "Admin") {
				return denied
			}
			if member.Role == input.Role {
				return nil
			}
			if input.Role == "Remove" {
				if err := tx.Exec("DELETE FROM app.workspace_members WHERE workspace_id=? AND user_id=?", w.ID, member.ID).Error; err != nil {
					return err
				}
			} else if err := tx.Exec("INSERT INTO app.workspace_members(workspace_id,user_id,role) VALUES(?,?,?) ON CONFLICT(workspace_id,user_id) DO UPDATE SET role=excluded.role", w.ID, member.ID, input.Role).Error; err != nil {
				return err
			}
			return tx.Exec("UPDATE app.workspaces SET member_version=member_version+1 WHERE id=?", w.ID).Error
		})
		switch err {
		case conflict:
			httpapi.Fail(c, 409, "CHANGED", err.Error())
		case denied:
			httpapi.Fail(c, 403, "FORBIDDEN", err.Error())
		case gorm.ErrRecordNotFound:
			httpapi.Fail(c, 404, "NOT_FOUND", "请检查团队权限或成员邮箱")
		default:
			if !httpapi.DatabaseError(c, err) {
				c.JSON(200, gin.H{"ok": true})
			}
		}
	})
}
