package config

import (
	"log"
	"os"
	"strings"
)

// API 与迁移程序共用连接配置。环境变量优先，本地 .env 文件只需要一行 DATABASE_URL。
func DatabaseURL() string {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn
	}
	raw, err := os.ReadFile(".env")
	if err != nil {
		log.Fatal("请在 services/api/.env 或环境变量中配置 DATABASE_URL")
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "DATABASE_URL="); ok && value != "" {
			return value
		}
	}
	log.Fatal("未找到 DATABASE_URL")
	return ""
}
