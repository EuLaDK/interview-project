package workspace

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
)

const unmanaged = ` NOT EXISTS(SELECT 1 FROM app.project_members m WHERE m.project_id=p.id AND m.role IN ('Owner','Admin'))`

func registerRecovery(api *gin.RouterGroup, db *gorm.DB) {
	group := api.Group("/:workspace/unmanaged")
	group.GET("", func(c *gin.Context) {
		items := []struct {
			Code    string `json:"code"`
			Version int64  `json:"version"`
		}{}
		err := db.WithContext(c.Request.Context()).Raw(`SELECT 'P-'||p.number AS code,p.member_version AS version
			FROM app.projects p JOIN app.workspaces w ON w.id=p.workspace_id
			JOIN app.workspace_members a ON a.workspace_id=w.id AND a.role='Owner' AND a.user_id=?
			WHERE 'W-'||w.number=? AND `+unmanaged+` ORDER BY p.number`, c.GetString("userID"), c.Param("workspace")).Scan(&items).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, items)
		}
	})
	group.PUT("", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Code, Email     string
			ExpectedVersion int64
		}](c)
		if !ok {
			return
		}
		email := strings.ToLower(strings.TrimSpace(input.Email))
		if email == "" || input.Code == "" || input.ExpectedVersion < 1 {
			httpapi.Fail(c, 400, "INVALID", "请提供项目编号、版本和团队成员邮箱")
			return
		}
		actor := c.GetString("userID")
		conflict := errors.New("项目管理状态或接收人资格已变化，请重新核对")
		err := db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			var workspaceID string
			if err := tx.Raw(`SELECT w.id FROM app.workspaces w JOIN app.workspace_members a ON a.workspace_id=w.id
				WHERE 'W-'||w.number=? AND a.role='Owner' AND a.user_id=? FOR SHARE OF w,a`, c.Param("workspace"), actor).Scan(&workspaceID).Error; err != nil {
				return err
			}
			if workspaceID == "" {
				return gorm.ErrRecordNotFound
			}
			var pid string
			if err := tx.Raw(`SELECT p.id FROM app.projects p WHERE p.workspace_id=? AND 'P-'||p.number=? AND p.member_version=? AND `+unmanaged+` FOR UPDATE OF p`, workspaceID, input.Code, input.ExpectedVersion).Scan(&pid).Error; err != nil {
				return err
			}
			if pid == "" {
				return conflict
			}
			var target struct{ ID, Role string }
			if err := tx.Raw(`SELECT u.id,coalesce(m.role,'') AS role FROM app.users u
				JOIN app.workspace_members t ON t.user_id=u.id AND t.workspace_id=?
				LEFT JOIN app.project_members m ON m.user_id=u.id AND m.project_id=?
				WHERE u.email=? FOR SHARE OF t`, workspaceID, pid, email).Scan(&target).Error; err != nil {
				return err
			}
			if target.ID == "" {
				return conflict
			}
			if err := tx.Exec(`INSERT INTO app.project_members(project_id,user_id,role) VALUES(?,?,'Owner')
				ON CONFLICT(project_id,user_id) DO UPDATE SET role='Owner'`, pid, target.ID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO app.member_changes(project_id,version,actor,subject,old_role,new_role) VALUES(?,?,?,?,?,'Owner')`, pid, input.ExpectedVersion+1, actor, target.ID, target.Role).Error; err != nil {
				return err
			}
			return tx.Exec("UPDATE app.projects SET member_version=member_version+1 WHERE id=?", pid).Error
		})
		switch err {
		case conflict:
			httpapi.Fail(c, 409, "CHANGED", err.Error())
		case gorm.ErrRecordNotFound:
			httpapi.Fail(c, 404, "NOT_FOUND", "空间不可见或无权管理")
		default:
			if !httpapi.DatabaseError(c, err) {
				c.JSON(200, gin.H{"version": input.ExpectedVersion + 1})
			}
		}
	})
}
