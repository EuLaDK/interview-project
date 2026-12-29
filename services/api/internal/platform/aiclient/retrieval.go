package aiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

var errRejected = errors.New("模拟服务拒绝输入")
var errInvalidResponse = errors.New("模拟服务响应无效")

// 使用泛型约束输出必须是指针，解码时会直接填入调用方的结果。记录一次实际请求的耗时和结果。
func Post[Result any](db *gorm.DB, path string, input any, output *Result) error {
	ctx := db.Statement.Context
	start := time.Now()
	err := send(ctx, path, input, output)
	duration := time.Since(start).Milliseconds()
	outcome := "OK"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		outcome = "TIMEOUT"
	case errors.Is(err, context.Canceled):
		outcome = "CANCELLED"
	case errors.Is(err, errRejected):
		outcome = "REJECTED"
	case errors.Is(err, errInvalidResponse):
		outcome = "INVALID_RESPONSE"
	case err != nil:
		outcome = "UNAVAILABLE"
	}
	// 取消请求也要计数。给统计写入单独的短超时，模拟服务无计费，日志故障不阻塞业务重试。
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	trace, _ := ctx.Value(traceKey{}).(reportTrace)
	if writeErr := db.WithContext(writeCtx).Exec(`INSERT INTO app.model_usage(project_id,task,model,payer,cost_micros,duration_ms,outcome,analysis_id,attempt)
        VALUES (?,?,'local-rules','FREE',0,?,?,nullif(substr(?::text,3),'')::bigint,nullif(?,0))`, project.Current(db), path, duration, outcome, trace.ID, trace.Attempt).Error; writeErr != nil {
		log.Print("本机调用统计未能写入")
	}
	return err
}

type traceKey struct{}
type reportTrace struct {
	ID      string
	Attempt int
}

func WithReport(db *gorm.DB, id string, attempt int) *gorm.DB {
	return db.WithContext(context.WithValue(db.Statement.Context, traceKey{}, reportTrace{id, attempt}))
}

// 调用内部服务时传递取消信号并限制响应体，调用方负责复核返回的业务编号。
func send(ctx context.Context, path string, input, output any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:8000/"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnprocessableEntity {
		return errRejected
	}
	if res.StatusCode != 200 {
		return errors.New("模拟服务不可用")
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(output); err != nil {
		return errors.Join(errInvalidResponse, err)
	}
	return nil
}
