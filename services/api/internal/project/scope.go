package project

import (
	"context"
	"gorm.io/gorm"
)

type scopeKey struct{}

// 只有通过成员校验的请求或从数据库领到任务的 worker 才能设置项目 UUID。
// GORM 在事务中继承 Context，避免多个并发请求共享一个可变的全局项目编号。
func WithID(parent context.Context, id string) context.Context {
	return context.WithValue(parent, scopeKey{}, id)
}

func Current(db *gorm.DB) string {
	id, ok := db.Statement.Context.Value(scopeKey{}).(string)
	if !ok || id == "" {
		panic("缺少项目上下文，禁止回退到演示项目")
	}
	return id
}
