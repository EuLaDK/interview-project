package workspace

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"os"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
)

func keyCipher() cipher.AEAD {
	key, err := base64.StdEncoding.DecodeString(os.Getenv("TRACEPLAN_MODEL_KEY_ENCRYPTION"))
	if err != nil || len(key) != 32 {
		return nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil
	}
	return aead
}

var keyFormat = regexp.MustCompile(`^[!-~]{12,512}$`)

func RegisterKeys(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("", func(c *gin.Context) {
		items := []struct {
			Provider  string    `json:"provider"`
			Mask      string    `json:"mask"`
			Version   int64     `json:"version"`
			UpdatedAt time.Time `json:"updatedAt"`
		}{}
		err := db.WithContext(c.Request.Context()).Raw(`SELECT provider,'••••'||suffix AS mask,version,updated_at FROM app.personal_model_keys WHERE user_id=? ORDER BY provider`, c.GetString("userID")).Scan(&items).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, gin.H{"enabled": keyCipher() != nil, "items": items})
		}
	})
	api.Match([]string{"PUT", "DELETE"}, "", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Provider        string
			Secret          string
			ExpectedVersion *int64
		}](c)
		if !ok {
			return
		}
		deleting := c.Request.Method == "DELETE"
		if input.ExpectedVersion == nil || *input.ExpectedVersion < 0 || !validProvider(input.Provider) ||
			(deleting && (*input.ExpectedVersion == 0 || input.Secret != "")) || (!deleting && !keyFormat.MatchString(input.Secret)) {
			httpapi.Fail(c, 400, "INVALID", "请核对供应商、版本和密钥格式")
			return
		}
		uid := c.GetString("userID")
		conn := db.WithContext(c.Request.Context())
		var result *gorm.DB
		if deleting {
			result = conn.Exec("DELETE FROM app.personal_model_keys WHERE user_id=? AND provider=? AND version=?", uid, input.Provider, *input.ExpectedVersion)
		} else {
			aead := keyCipher()
			if aead == nil {
				httpapi.Fail(c, 503, "KEY_STORAGE_DISABLED", "服务器未配置密钥加密")
				return
			}
			sealed := aead.Seal(nil, nil, []byte(input.Secret), []byte(uid+"/"+input.Provider))
			suffix := input.Secret[len(input.Secret)-4:]
			if *input.ExpectedVersion == 0 {
				result = conn.Exec(`INSERT INTO app.personal_model_keys(user_id,provider,sealed,suffix) VALUES(?,?,?,?) ON CONFLICT(user_id,provider) DO NOTHING`, uid, input.Provider, sealed, suffix)
			} else {
				result = conn.Exec(`UPDATE app.personal_model_keys SET sealed=?,suffix=?,updated_at=clock_timestamp(),version=DEFAULT WHERE user_id=? AND provider=? AND version=?`, sealed, suffix, uid, input.Provider, *input.ExpectedVersion)
			}
		}
		if httpapi.DatabaseError(c, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(c, 409, "CHANGED", "密钥已变化，请核对后重试")
			return
		}
		c.JSON(200, gin.H{"ok": true})
	})
}

func validProvider(s string) bool { return s == "openai" || s == "deepseek" || s == "anthropic" }
