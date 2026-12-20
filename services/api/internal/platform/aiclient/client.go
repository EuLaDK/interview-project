package aiclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"traceplan/api/internal/project"
)

func Analyze(proposal string, sources map[string]string, target string, invitation bool) ([]project.Finding, error) {
	body, err := json.Marshal(map[string]any{"proposedDescription": proposal, "sources": sources, "target": target, "invitation": invitation})
	if err != nil {
		return nil, err
	}
	// Python 是独立进程。限制等待时间，避免分析服务故障时导致请求一直等不到结果。
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Post("http://127.0.0.1:8000/analyze", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("无法连接 Python 分析服务，请启动后重试")
	}
	defer response.Body.Close()
	if response.StatusCode == 422 {
		return nil, errors.New("请输入「新发邀请链接有效期为 24 小时。」支持 1 至 48 小时。")
	}
	var findings []project.Finding
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&findings) != nil || findings == nil || (invitation && len(findings) != 3) {
		return nil, errors.New("分析未返回完整依据")
	}
	return findings, nil
}
