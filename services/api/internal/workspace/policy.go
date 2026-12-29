package workspace

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
)

var ErrPolicy = errors.New("团队未授权该供应商或付费方式")

type modelPolicy struct {
	Providers    []string `json:"providers" gorm:"serializer:json"`
	PersonalKeys bool     `json:"personalKeys"`
	Version      int64    `json:"version"`
}

func registerModelPolicy(api *gin.RouterGroup, db *gorm.DB) {
	group := api.Group("/:workspace/model-policy")
	group.GET("/history", func(c *gin.Context) {
		items := []struct {
			Version      int64     `json:"version"`
			Actor        string    `json:"actor"`
			Providers    []string  `json:"providers" gorm:"serializer:json"`
			PersonalKeys bool      `json:"personalKeys"`
			ChangedAt    time.Time `json:"changedAt"`
		}{}
		err := db.WithContext(c.Request.Context()).Raw(`SELECT h.version,u.email AS actor,h.providers,h.personal_keys_allowed AS personal_keys,h.changed_at
			FROM app.model_policy_changes h JOIN app.users u ON u.id=h.actor
			JOIN app.workspaces w ON w.id=h.workspace_id
			JOIN app.workspace_members m ON m.workspace_id=w.id AND m.role IN ('Owner','Admin') AND m.user_id=?
			WHERE 'W-'||w.number=? ORDER BY h.version DESC LIMIT 50`, c.GetString("userID"), c.Param("workspace")).Scan(&items).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, items)
		}
	})
	group.GET("", func(c *gin.Context) {
		var p modelPolicy
		result := db.WithContext(c.Request.Context()).Raw(`SELECT w.model_providers AS providers,w.personal_keys_allowed AS personal_keys,w.policy_version AS version
			FROM app.workspaces w JOIN app.workspace_members a ON a.workspace_id=w.id WHERE a.user_id=? AND 'W-'||w.number=?`, c.GetString("userID"), c.Param("workspace")).Scan(&p)
		if httpapi.DatabaseError(c, result.Error) {
			return
		}
		if result.RowsAffected == 0 {
			httpapi.Fail(c, 404, "NOT_FOUND", "团队不可见")
			return
		}
		c.JSON(200, p)
	})
	group.PUT("", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Providers       []string
			PersonalKeys    *bool
			ExpectedVersion int64
		}](c)
		if !ok {
			return
		}
		slices.Sort(input.Providers)
		if input.Providers == nil || input.PersonalKeys == nil || input.ExpectedVersion < 1 || len(slices.Compact(input.Providers)) != len(input.Providers) {
			httpapi.Fail(c, 400, "INVALID", "请核对供应商、个人密钥策略和版本")
			return
		}
		for _, provider := range input.Providers {
			if !validProvider(provider) {
				httpapi.Fail(c, 400, "INVALID", "未知供应商")
				return
			}
		}
		encoded, _ := json.Marshal(input.Providers)
		uid := c.GetString("userID")
		result := db.WithContext(c.Request.Context()).Exec(`WITH allowed AS (
			SELECT w.id FROM app.workspaces w JOIN app.workspace_members a ON a.workspace_id=w.id
			WHERE a.user_id=? AND a.role IN ('Owner','Admin') AND 'W-'||w.number=? AND w.policy_version=?
			FOR UPDATE OF w FOR SHARE OF a
		), updated AS (
			UPDATE app.workspaces w SET model_providers=?::jsonb,personal_keys_allowed=?,policy_version=policy_version+1
			FROM allowed a WHERE w.id=a.id RETURNING w.id,w.policy_version,w.model_providers,w.personal_keys_allowed
		) INSERT INTO app.model_policy_changes(workspace_id,version,actor,providers,personal_keys_allowed)
			SELECT id,policy_version,?,model_providers,personal_keys_allowed FROM updated`, uid, c.Param("workspace"), input.ExpectedVersion, string(encoded), *input.PersonalKeys, uid)
		if httpapi.DatabaseError(c, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(c, 409, "CHANGED", "团队权限或策略已变化，请重新核对")
			return
		}
		c.JSON(200, modelPolicy{input.Providers, *input.PersonalKeys, input.ExpectedVersion + 1})
	})
}
