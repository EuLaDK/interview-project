package permission

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func transferOwner(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != "Owner" {
			httpapi.Fail(c, 403, "FORBIDDEN", "仅项目负责人可转交项目")
			return
		}
		input, ok := httpapi.Bind[struct {
			Email           string
			ExpectedVersion int64
		}](c)
		if !ok {
			return
		}
		email := strings.TrimSpace(strings.ToLower(input.Email))
		if email == "" || input.ExpectedVersion < 1 {
			httpapi.Fail(c, 400, "INVALID", "请选择接收人并核对成员版本")
			return
		}
		conn := db.WithContext(c.Request.Context())
		pid, uid := project.Current(conn), c.GetString("userID")
		conflict := errors.New("负责人、成员版本或接收人资格已变化，请重新核对")
		err := conn.Transaction(func(tx *gorm.DB) error {
			var version int64
			if err := tx.Raw(`SELECT member_version FROM app.projects WHERE id=? FOR UPDATE`, pid).Scan(&version).Error; err != nil {
				return err
			}
			if version != input.ExpectedVersion {
				return conflict
			}
			var target struct{ ID, Role string }
			result := tx.Raw(`SELECT m.user_id AS id,m.role FROM app.projects p
				JOIN app.project_members a ON a.project_id=p.id AND a.user_id=? AND a.role='Owner'
				JOIN app.project_members m ON m.project_id=p.id AND m.role<>'Owner'
				JOIN app.workspace_members w ON w.workspace_id=p.workspace_id AND w.user_id=m.user_id
				JOIN app.users u ON u.id=m.user_id WHERE p.id=? AND u.email=?
				FOR UPDATE OF a,m FOR SHARE OF w`, uid, pid, email).Scan(&target)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return conflict
			}
			// 先释放唯一负责人位置，两个角色及各自的变更记录一起提交。
			for _, change := range []struct{ subject, from, to string }{
				{uid, "Owner", "Admin"}, {target.ID, target.Role, "Owner"},
			} {
				version++
				if err := tx.Exec("UPDATE app.project_members SET role=? WHERE project_id=? AND user_id=?", change.to, pid, change.subject).Error; err != nil {
					return err
				}
				if err := tx.Exec(`INSERT INTO app.member_changes(project_id,version,actor,subject,old_role,new_role) VALUES(?,?,?,?,?,?)`, pid, version, uid, change.subject, change.from, change.to).Error; err != nil {
					return err
				}
			}
			return tx.Exec("UPDATE app.projects SET member_version=? WHERE id=?", version, pid).Error
		})
		if err == conflict {
			httpapi.Fail(c, 409, "CHANGED", err.Error())
			return
		}
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, gin.H{"version": input.ExpectedVersion + 2})
		}
	}
}
