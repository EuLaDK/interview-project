package main

import (
	"context"
	"gorm.io/gorm"
	"log"
	"os"
	"path/filepath"
	"traceplan/api/internal/platform/config"
	"traceplan/api/internal/platform/database"
)

func main() {
	db, err := database.NewPostgres(context.Background(), config.DatabaseURL())
	if err != nil {
		log.Fatal("无法连接数据库，请检查 DATABASE_URL")
	}
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil || len(files) == 0 {
		log.Fatal("请从 services/api 目录运行迁移")
	}
	if err := db.Exec(`CREATE SCHEMA IF NOT EXISTS app;
 CREATE TABLE IF NOT EXISTS app.schema_migrations(name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`).Error; err != nil {
		log.Fatal(err)
	}
	for _, path := range files {
		name := filepath.Base(path)
		script, err := os.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		// 标记和 SQL 在同一个事务里。若执行失败，版本标记一并回滚，下次可以安全重试。
		err = db.Transaction(func(tx *gorm.DB) error {
			result := tx.Exec("INSERT INTO app.schema_migrations(name) VALUES (?) ON CONFLICT DO NOTHING", name)
			if result.Error != nil || result.RowsAffected == 0 {
				return result.Error
			}
			log.Printf("执行 %s", name)
			return tx.Exec(string(script)).Error
		})
		if err != nil {
			log.Fatalf("迁移 %s 失败: %v", name, err)
		}
	}
	log.Print("数据库迁移完成")
}
