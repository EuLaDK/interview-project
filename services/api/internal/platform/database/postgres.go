package database

import (
	"context"
	"fmt"
	"log"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 这里不刻意用gin.Context
// 原因1、NewPostgres是在main()启动、准备连接池时调用的，整个程序只调一次。这时候HTTP服务都还没启动，没有任何前端请求进来，没有*gin.Context
// 2、分成解耦，数据库层不应该依赖Gin
// *gin.Context属于HTTP接口层（Handler），里面放的是路由参数、HTTP Header、c.JSON()等和网络请求相关的东西
// database、repository数据基础设施/数据层，它们只需要标准库的content.Context（用于控制超时、取消查询）
func NewPostgres(ctx context.Context, dsn string) (*gorm.DB, error) {
	// 错误和慢查询日志保留 SQL 模板，正文、会话内容和账号参数不插值。
	sqlLog := logger.New(log.Default(), logger.Config{SlowThreshold: time.Second, LogLevel: logger.Warn, ParameterizedQueries: true})
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: sqlLog})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB: %w", err)
	}
	// 最大连接
	sqlDB.SetMaxOpenConns(20)
	// 最大空闲连接
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute) // 一条连接最多存活多久，到时间就销毁，避免数据库侧长时间旧连接异常
	// sqlDB.SetConnMaxIdleTime(5) // 一条连接最多空闲放多久

	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}
