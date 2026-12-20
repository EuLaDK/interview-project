package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

var ErrDuplicate = errors.New("email already registered")
var ErrLogin = errors.New("invalid credentials")

func Digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func register(db *gorm.DB, email, password string) (string, error) {
	// bcrypt 会自动加入随机盐。登录时用 CompareHashAndPassword 比对，数据库无需保存明文密码。
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	var id string
	err = db.Transaction(func(tx *gorm.DB) error {
		result := tx.Raw("INSERT INTO app.users(email,password_hash) VALUES (?,?) ON CONFLICT DO NOTHING RETURNING id", email, string(hash)).Scan(&id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrDuplicate
		}
		if err := tx.Exec("INSERT INTO app.workspaces(name,personal_owner) VALUES ('个人空间',?)", id).Error; err != nil {
			return err
		}
		// 项目只有一个 Owner。唯一索引保证同时注册时也只有一个账号能获得初始权限。
		return tx.Exec("INSERT INTO app.project_members (project_id,user_id,role) VALUES (?,?,'Owner') ON CONFLICT DO NOTHING", project.ID, id).Error
	})
	return id, err
}

func login(db *gorm.DB, email, password string) (string, error) {
	var user struct{ ID, PasswordHash string }
	result := db.Table("app.users").Select("id,password_hash").Where("email=?", email).Scan(&user)
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected == 0 || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return "", ErrLogin
	}
	return user.ID, nil
}

func createSession(db *gorm.DB, id string) (string, error) {
	token := rand.Text()
	err := db.Exec("INSERT INTO app.sessions(token_hash,user_id,expires_at) VALUES (?,?,now()+interval '12 hours')", Digest(token), id).Error
	return token, err
}
