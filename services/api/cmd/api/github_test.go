package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"
)

type fakeIssues struct {
	t           *testing.T
	state       string
	sec, writes int
}

func (f *fakeIssues) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasPrefix(r.URL.Path, "/repos/demo/test/pulls/7") {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer test-pull-only" {
			f.t.Fatal("PR 读取凭据错误")
		}
		data := `{"number":7,"changed_files":1,"base":{"repo":{"id":42},"sha":"base"},"head":{"sha":"sample-head"}}`
		if strings.HasSuffix(r.URL.Path, "/files") {
			data = `[{"filename":"export_test.go","status":"modified","additions":1,"patch":"+checkExport()"}]`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	}
	if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer test-only" {
		f.t.Fatal("不应发送这个请求")
	}
	payload := `{"id":42}`
	switch r.URL.Path {
	case "/repos/demo/test":
		if r.Method != "GET" {
			f.t.Fatal("仓库只能读取")
		}
	case "/repos/demo/test/issues/17":
		if r.Method == "PATCH" {
			b, _ := io.ReadAll(r.Body)
			if string(b) != `{"state":"open"}` {
				f.t.Fatalf("非预期的写入 %s", b)
			}
			f.writes++
			f.sec++
			f.state = "open"
		}
		payload = fmt.Sprintf(`{"state":"%s","updated_at":"2026-12-29T08:00:%02dZ","html_url":"https://github.com/demo/test/issues/17"}`, f.state, f.sec)
	default:
		f.t.Fatal("错误的 Issue 地址")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
}

func sendDelivery(t *testing.T, tx *gorm.DB, project string) func(string, string, string, bool, int) {
	t.Helper()
	const secret = "local-test-webhook-secret"
	t.Setenv("TRACEPLAN_GITHUB_PROJECT", project)
	t.Setenv("TRACEPLAN_GITHUB_REPOSITORY_ID", "42")
	t.Setenv("TRACEPLAN_GITHUB_REPOSITORY", "demo/test")
	t.Setenv("TRACEPLAN_GITHUB_WEBHOOK_SECRET", secret)
	router := routes(tx)
	return func(delivery, event, body string, signed bool, want int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/github/webhook", strings.NewReader(body))
		req.Header.Set("X-GitHub-Event", event)
		req.Header.Set("X-GitHub-Delivery", delivery)
		if signed {
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write([]byte(body))
			req.Header.Set("X-Hub-Signature-256", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != want {
			t.Errorf("投递 %s 返回 %d，预期 %d", delivery, response.Code, want)
		}
	}
}

func mergeDelivery(t *testing.T, tx *gorm.DB, project string) func(string, int, int, bool, int) {
	send := sendDelivery(t, tx, project)
	return func(delivery string, repository, number int, signed bool, want int) {
		body := fmt.Sprintf(`{"action":"closed","number":%d,"repository":{"id":%d,"full_name":"demo/test"},"pull_request":{"merged":true,"merged_at":"2026-12-29T08:00:00Z"}}`, number, repository)
		send(delivery, "pull_request", body, signed, want)
	}
}

func checkDelivery(t *testing.T, tx *gorm.DB, project string, pull int) func(int, string, string, string) {
	send := sendDelivery(t, tx, project)
	return func(run int, name, head, outcome string) {
		body := fmt.Sprintf(`{"action":"completed","repository":{"id":42,"full_name":"demo/test"},
        "check_run":{"id":%d,"name":"%s","app":{"id":17},"head_sha":"%s","conclusion":"%s",
        "completed_at":"2026-12-29T09:00:00Z","pull_requests":[{"number":%d,"base":{"repo":{"id":42}}}]}}`,
			run, name, strings.Repeat(head, 40), outcome, pull)
		send(fmt.Sprintf("check-%d", run), "check_run", body, true, 204)
	}
}
