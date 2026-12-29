package workspace

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

const grantValid = `g.active AND g.key_version=k.version AND g.policy_version=w.policy_version
 AND w.personal_keys_allowed AND jsonb_exists(w.model_providers,k.provider)`

// 仅供 Go 调用端在发起请求前使用。revision 绑定用户明确选择的授权，旧任务不能改用新授权。
func WithPersonalKey(db *gorm.DB, uid, provider string, revision int64, use func([]byte) error) error {
	var row struct{ Sealed []byte }
	result := db.Raw(`SELECT k.sealed FROM app.projects p
  JOIN app.project_members m ON m.project_id=p.id AND m.user_id=? AND m.role<>'Viewer'
  JOIN app.workspaces w ON w.id=p.workspace_id
  JOIN app.model_key_grants g ON g.workspace_id=w.id AND g.user_id=m.user_id
  JOIN app.personal_model_keys k ON k.user_id=g.user_id AND k.provider=g.provider
  WHERE p.id=? AND g.provider=? AND g.revision=? AND `+grantValid, uid, project.Current(db), provider, revision).Scan(&row)
	if result.Error != nil {
		return result.Error
	}
	aead := keyCipher()
	if result.RowsAffected != 1 || aead == nil {
		return ErrPolicy
	}
	secret, err := aead.Open(nil, nil, row.Sealed, []byte(uid+"/"+provider))
	if err != nil {
		return ErrPolicy
	}
	defer clear(secret)
	return use(secret)
}

func registerGrants(api *gin.RouterGroup, db *gorm.DB) {
	group := api.Group("/:workspace/key-grants")
	group.GET("", func(c *gin.Context) {
		items := []struct {
			Provider      string `json:"provider"`
			Mask          string `json:"mask"`
			KeyVersion    int64  `json:"keyVersion"`
			PolicyVersion int64  `json:"policyVersion"`
			Revision      int64  `json:"revision"`
			Active        bool   `json:"active"`
		}{}
		err := db.WithContext(c.Request.Context()).Raw(`SELECT k.provider,'••••'||k.suffix AS mask,k.version AS key_version,w.policy_version,
    coalesce(g.revision,0) AS revision,coalesce((`+grantValid+`),false) AS active
    FROM app.workspaces w JOIN app.workspace_members a ON a.workspace_id=w.id
    JOIN app.personal_model_keys k ON k.user_id=a.user_id
    LEFT JOIN app.model_key_grants g ON g.workspace_id=w.id AND g.user_id=k.user_id AND g.provider=k.provider
    WHERE 'W-'||w.number=? AND a.user_id=? AND w.personal_keys_allowed AND jsonb_exists(w.model_providers,k.provider)
    ORDER BY k.provider`, c.Param("workspace"), c.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, items)
		}
	})
	group.PUT("", func(c *gin.Context) {
		in, ok := httpapi.Bind[struct {
			Provider                  string
			KeyVersion, PolicyVersion int64
			Revision                  *int64
			Active                    *bool
		}](c)
		if !ok {
			return
		}
		if !validProvider(in.Provider) || in.KeyVersion < 1 || in.PolicyVersion < 1 || in.Revision == nil || *in.Revision < 0 || in.Active == nil {
			httpapi.Fail(c, 400, "INVALID", "请核对密钥、策略及授权版本")
			return
		}
		sql := `WITH eligible AS (
    SELECT w.id,k.user_id,k.provider,k.version,w.policy_version FROM app.workspaces w
    JOIN app.workspace_members a ON a.workspace_id=w.id
    JOIN app.personal_model_keys k ON k.user_id=a.user_id
    WHERE 'W-'||w.number=? AND a.user_id=? AND k.provider=? AND k.version=? AND w.policy_version=?
    AND w.personal_keys_allowed AND jsonb_exists(w.model_providers,k.provider) FOR SHARE OF w,a,k
  ) `
		args := []any{c.Param("workspace"), c.GetString("userID"), in.Provider, in.KeyVersion, in.PolicyVersion, *in.Active}
		if *in.Revision == 0 {
			sql += `INSERT INTO app.model_key_grants(workspace_id,user_id,provider,key_version,policy_version,active)
      SELECT id,user_id,provider,version,policy_version,? FROM eligible ON CONFLICT DO NOTHING`
		} else {
			sql += `UPDATE app.model_key_grants g SET active=?,revision=DEFAULT,key_version=e.version,policy_version=e.policy_version,changed_at=clock_timestamp()
      FROM eligible e WHERE g.workspace_id=e.id AND g.user_id=e.user_id AND g.provider=e.provider AND g.revision=?`
			args = append(args, *in.Revision)
		}
		result := db.WithContext(c.Request.Context()).Exec(sql, args...)
		if httpapi.DatabaseError(c, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(c, 409, "CHANGED", "团队权限、密钥或授权版本已变化")
			return
		}
		c.JSON(200, gin.H{"ok": true})
	})
}
