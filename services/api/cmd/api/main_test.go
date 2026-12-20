package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"traceplan/api/internal/analysis"
	"traceplan/api/internal/platform/database"
	"traceplan/api/internal/project"
)

func TestLocalWorkflow(t *testing.T) {
	dsn := os.Getenv("TRACEPLAN_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要本地演示库和 Python 模拟服务")
	}
	db, err := database.NewPostgres(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	// 最外层事务只供测试使用，内部保存成功也会在测试结束时回滚，保留原始需求。
	tx := db.Begin()
	defer tx.Rollback()
	router := routes(tx)
	// 用独立的事务内会话验证鉴权，测试账号不会成为真实项目负责人。
	account := httptest.NewRecorder()
	register := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(`{"email":"workflow@example.test","password":"local-test-account"}`))
	register.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(account, register)
	if account.Code != 200 {
		t.Fatal(account.Body.String())
	}
	if err := tx.Exec(`INSERT INTO app.project_members(project_id,user_id,role) SELECT ?,id,'Admin' FROM app.users WHERE email='workflow@example.test' ON CONFLICT DO NOTHING`, project.ID).Error; err != nil {
		t.Fatal(err)
	}
	key := "workflow-test"
	call := func(method, path, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/projects/P-1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(account.Result().Cookies()[0])
		req.Header.Set("Idempotency-Key", key)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		return response.Body.Bytes()
	}
	read := func() project.Project {
		var data project.Project
		if err := json.Unmarshal(call("GET", "", "", 200), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	var card project.Card
	if err := json.Unmarshal(call("POST", "/requirements", `{"title":"测试","description":"初稿"}`, 201), &card); err != nil {
		t.Fatal(err)
	}
	path := "/requirements/" + card.ID
	call("PATCH", path, `{"expectedVersion":1,"description":"新稿"}`, 200)
	call("PATCH", path, `{"expectedVersion":1,"description":"过期提交"}`, 409)
	data := read()
	if data.Cards[card.ID].Description != "新稿" || len(data.History) == 0 {
		t.Fatal("草稿版本不正确")
	}
	var queued struct{ AnalysisID string }
	if err := json.Unmarshal(call("POST", "/requirements/REQ-008/analyses", `{"expectedVersion":3,"proposedDescription":"新发邀请链接有效期为 24 小时。"}`, 202), &queued); err != nil {
		t.Fatal(err)
	}
	report := "/analyses/" + queued.AnalysisID
	approve := report + "/groups/G-1/approve"
	if processed, err := analysis.ProcessNext(tx); err != nil || !processed {
		t.Fatalf("分析任务未完成 %v", err)
	}
	call("POST", approve, `{"expectedVersion":1}`, 409)
	call("POST", report+"/answers", `{"expectedVersion":1,"questionId":"Q-018","answer":"每次重发时都生成新链接。"}`, 202)
	if read().Cards["REQ-008"].Version != 3 {
		t.Fatal("答复不应发布")
	}
	// 撤回管理员权限后，先前登录的会话也不能批准。
	changeRole := func(role string) {
		t.Helper()
		if err := tx.Exec("UPDATE app.project_members SET role=? WHERE project_id=? AND user_id=(SELECT id FROM app.users WHERE email='workflow@example.test')", role, project.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	changeRole("Member")
	call("POST", approve, `{"expectedVersion":2}`, 403)
	changeRole("Admin")
	// 模拟另一个标签页准备好第二份报告，先批准第一份。
	var other struct{ AnalysisID string }
	if err := json.Unmarshal(call("POST", "/requirements/REQ-008/analyses", `{"expectedVersion":3,"proposedDescription":"新发邀请链接有效期为 12 小时。"}`, 202), &other); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ProcessNext(tx); err != nil {
		t.Fatal(err)
	}
	otherPath := "/analyses/" + other.AnalysisID
	call("POST", otherPath+"/answers", `{"expectedVersion":1,"questionId":"Q-018","answer":"每次重发时都生成新链接。"}`, 202)
	for attempt := 0; attempt < 2; attempt++ {
		call("POST", approve, `{"expectedVersion":2}`, 200)
	}
	key = "second-request"
	if response := call("POST", otherPath+"/groups/G-1/approve", `{"expectedVersion":2}`, 409); !strings.Contains(string(response), "PLAN_STALE") {
		t.Fatal(string(response))
	}
	data = read()
	if data.Cards["REQ-008"].Version != 4 || len(data.Tasks) != 4 || data.Cards["REQ-022"].Version != 1 {
		t.Fatal("整组发布或幂等检查失败")
	}
	call("POST", "/requirements/REQ-008/analyses", `{"expectedVersion":4,"proposedDescription":"不支持的提案"}`, 202)
	if _, err := analysis.ProcessNext(tx); err != nil {
		t.Fatal(err)
	}
	data = read()
	if data.Reports[len(data.Reports)-1].Status != "FAILED" || data.Cards["REQ-008"].Version != 4 {
		t.Fatal("失败的分析不能影响正式需求")
	}
	call("POST", "/requirements/REQ-008/analyses", `{"expectedVersion":4,"proposedDescription":"新发邀请链接有效期为 12 小时。"}`, 202)
	if _, err := analysis.ProcessNext(tx); err != nil {
		t.Fatal(err)
	}
	data = read()
	followUp := data.Reports[len(data.Reports)-1]
	if followUp.Status != "READY" || len(followUp.Groups[0].Changes) != 2 {
		t.Fatal("已确认的重发规则不应重复修改")
	}
	call("POST", "/analyses/"+followUp.ID+"/groups/G-1/approve", `{"expectedVersion":1}`, 200)
	data = read()
	if data.Cards["REQ-008"].Version != 5 || len(data.Tasks) != 6 {
		t.Fatal("后续发布失败")
	}
}
