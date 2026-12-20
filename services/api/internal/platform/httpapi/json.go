package httpapi

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

func Fail(ctx *gin.Context, status int, code, message string) {
	ctx.AbortWithStatusJSON(status, gin.H{"code": code, "message": message})
}

// T 是调用方指定的请求结构体。不同接口共用解析逻辑，返回值仍保留各自的字段类型。
func Bind[T any](ctx *gin.Context) (T, bool) {
	var input T
	decoder := json.NewDecoder(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 1<<20))
	// 拒绝多余字段，第二次 Decode 应该读到文件末尾，防止一个请求夹带两份 JSON。
	decoder.DisallowUnknownFields()
	if ctx.ContentType() != "application/json" || decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		Fail(ctx, 400, "INVALID", "请检查提交内容")
		return input, false
	}
	return input, true
}

func Valid(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && utf8.RuneCountInString(text) <= limit
}

func Conflict(ctx *gin.Context, version int) {
	ctx.AbortWithStatusJSON(409, gin.H{"code": "VERSION_CONFLICT", "currentVersion": version, "message": "内容已更新，请核对最新版本后再提交。"})
}

// 数据库错误可能含表名和 SQL，详细原因只留给服务端日志。
func DatabaseError(ctx *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	ctx.Error(err)
	Fail(ctx, 500, "DATABASE_ERROR", "数据库操作失败，请检查服务日志")
	return true
}
