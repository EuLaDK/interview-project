package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"traceplan/api/internal/analysis"
	"traceplan/api/internal/platform/database"
	"traceplan/api/internal/project"
)

func decodeResult[T any](test *testing.T, body []byte) T {
	test.Helper()
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		test.Fatal(err)
	}
	return value
}

func TestPrivateProjects(test *testing.T) {
	dsn := os.Getenv("TRACEPLAN_TEST_DATABASE_URL")
	if dsn == "" {
		test.Skip("需要本地 PostgreSQL 和 Python 分析服务")
	}
	db, err := database.NewPostgres(context.Background(), dsn)
	if err != nil {
		test.Fatal(err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	router := routes(tx)
	var session *http.Cookie
	call := func(method, path, body string, status int) []byte {
		test.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", path)
		if session != nil {
			req.AddCookie(session)
		}
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		if result.Code != status {
			test.Fatalf("%s %s: %d %s", method, path, result.Code, result.Body.String())
		}
		if path == "/auth/register" {
			session = result.Result().Cookies()[0]
		}
		return result.Body.Bytes()
	}
	call("GET", "/projects", "", 401)
	call("GET", "/inbox", "", 401)
	call("POST", "/auth/register", `{"email":"alice@example.test","password":"test-account"}`, 200)
	alice := session
	first := decodeResult[project.Summary](test, call("POST", "/projects", `{"name":"甲项目"}`, 201))
	path := "/projects/" + first.Code
	call("POST", path+"/requirements", `{"title":"甲","description":"甲的私有草稿"}`, 201)
	call("POST", "/auth/register", `{"email":"bob@example.test","password":"test-account"}`, 200)
	bob := session
	if string(call("GET", "/projects", "", 200)) != "[]" {
		test.Fatal("新账号可见其他项目")
	}
	second := decodeResult[project.Summary](test, call("POST", "/projects", `{"name":"乙项目"}`, 201))
	if first.Workspace == second.Workspace {
		test.Fatal("个人空间重复")
	}
	other := "/projects/" + second.Code
	call("POST", other+"/requirements", `{"title":"乙","description":"乙的私有草稿","acceptanceCriteria":["过期后无法登录"]}`, 201)
	cardPath := "/requirements/REQ-001"
	call("GET", path+cardPath, "", 404)
	session = alice
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Viewer"}`, 200)
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Member"}`, 200)
	call("POST", path+"/tasks", `{"title":"仅甲可见","status":"待处理","priority":"高","assignee":"bob@example.test"}`, 201)
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Viewer"}`, 200)
	session = bob
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "仅甲可见") {
		test.Fatal("跨项目待办缺少分配给我的任务")
	}
	if decodeResult[project.Card](test, call("GET", path+cardPath, "", 200)).Title != "甲" {
		test.Fatal("同编号读取串项目")
	}
	call("PATCH", path+cardPath, `{"description":"越权"}`, 403)
	session = alice
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Remove"}`, 200)
	session = bob
	call("GET", path+cardPath+"?version=1", "", 404)
	call("GET", path, "", 404)
	if string(call("GET", "/inbox", "", 200)) != "[]" {
		test.Fatal("撤权后仍有其他项目的待办")
	}
	if decodeResult[project.Card](test, call("GET", other+cardPath, "", 200)).Title != "乙" {
		test.Fatal("撤权影响其他项目")
	}

	// 用真实 Python 服务分析并审批两份草稿，第二份通过显式引用回查第一份已发布的快照。
	publish := func(code, description string) project.Report {
		data := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/"+code+"/analyses", `{"expectedVersion":1,"proposedDescription":"`+description+`"}`, 202))
		if processed, err := analysis.ProcessNext(tx); err != nil || !processed {
			test.Fatalf("领取分析失败 %v", err)
		}
		reportPath := other + "/analyses/" + data.AnalysisID
		report := decodeResult[project.Report](test, call("GET", reportPath, "", 200))
		if report.Status != "READY" {
			test.Fatalf("报告状态 %s %s", report.Status, report.Error)
		}
		if !strings.Contains(string(call("GET", "/inbox", "", 200)), report.ID) {
			test.Fatal("工作台缺少待审批提案")
		}
		call("POST", reportPath+"/groups/G-1/approve", `{"expectedVersion":1}`, 200)
		return report
	}
	publish("REQ-001", "乙的私有草稿")
	call("POST", other+"/requirements", `{"title":"关联项","description":"参考 [REQ-001]"}`, 201)
	report := publish("REQ-002", "参考 [REQ-001]")
	if len(report.Findings) != 1 || report.Findings[0].Quote != "乙的私有草稿" || report.Findings[0].Version != 2 {
		test.Fatalf("引用错误 %+v", report)
	}
	data := decodeResult[project.Project](test, call("GET", other, "", 200))
	if len(data.Tasks) != 2 || len(data.History) != 2 || data.Cards["REQ-001"].Status != "CONFIRMED" {
		test.Fatal("发布、快照或任务错误")
	}
	call("POST", other+"/requirements", `{"title":"送审后修改","description":"原文"}`, 201)
	queued := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/REQ-003/analyses", `{"expectedVersion":1,"proposedDescription":"原文"}`, 202))
	if _, err := analysis.ProcessNext(tx); err != nil {
		test.Fatal(err)
	}
	call("PATCH", other+"/requirements/REQ-003", `{"expectedVersion":1,"description":"修订稿"}`, 200)
	stale := other + "/analyses/" + queued.AnalysisID
	if decodeResult[project.Report](test, call("GET", stale, "", 200)).Status != "STALE" {
		test.Fatal("报告没有失效")
	}
	call("POST", stale+"/groups/G-1/approve", `{"expectedVersion":1}`, 409)
	resubmit := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/REQ-003/analyses", `{"expectedVersion":2,"proposedDescription":"修订稿"}`, 202))
	if _, err := analysis.ProcessNext(tx); err != nil {
		test.Fatal(err)
	}
	returned := other + "/analyses/" + resubmit.AnalysisID + "/groups/G-1"
	call("POST", returned+"/reject", `{"expectedVersion":1,"reason":"  "}`, 400)
	for attempt := 0; attempt < 2; attempt++ {
		call("POST", returned+"/reject", `{"expectedVersion":1,"reason":"补充验收标准"}`, 200)
	}
	call("POST", returned+"/reject", `{"expectedVersion":1,"reason":"另一个原因"}`, 409)
	call("POST", returned+"/approve", `{"expectedVersion":1}`, 409)
	afterReturn := decodeResult[project.Project](test, call("GET", other, "", 200))
	if len(afterReturn.Tasks) != 2 || afterReturn.Cards["REQ-003"].Status != "DRAFT" || afterReturn.Reports[len(afterReturn.Reports)-1].ReturnReason != "补充验收标准" {
		test.Fatal("退回不应产生正式版本或任务")
	}
	// 两条现行资料承诺了不同的业务额度。答复第一项之后第二项仍须保留，审批不能提前通过。
	for _, code := range []string{"REQ-004", "REQ-005"} {
		call("POST", other+"/requirements", `{"title":"额度说明","description":"专业版说明每月 90 次分析。"}`, 201)
		publish(code, "专业版说明每月 90 次分析。")
	}
	call("POST", other+"/requirements", `{"title":"调低额度","description":"专业版每月含 60 次分析。"}`, 201)
	proposal := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/REQ-006/analyses", `{"expectedVersion":1,"proposedDescription":"专业版每月含 60 次分析。"}`, 202))
	if _, err := analysis.ProcessNext(tx); err != nil {
		test.Fatal(err)
	}
	change := other + "/analyses/" + proposal.AnalysisID
	call("POST", change+"/answers", `{"expectedVersion":1,"questionId":"review-REQ-004","answer":"旧客户保留原额度"}`, 202)
	call("POST", change+"/groups/G-1/approve", `{"expectedVersion":2}`, 409)
	call("POST", change+"/answers", `{"expectedVersion":2,"questionId":"review-REQ-004","answer":"重复答复"}`, 400)
	call("POST", change+"/answers", `{"expectedVersion":2,"questionId":"review-REQ-005","answer":"新额度只适用于新签约客户"}`, 202)
	call("POST", change+"/groups/G-1/approve", `{"expectedVersion":3}`, 200)
	final := decodeResult[project.Report](test, call("GET", change, "", 200))
	if len(final.Findings) != 2 || final.Findings[0].Reviewer != "bob@example.test" || len(final.Groups[0].Changes) != 1 {
		test.Fatal("处理决定或变更范围错误")
	}
	// CI 成功但没有覆盖当前标准时，负责人也不能一键通过。
	accept := other + cardPath + "/acceptance"
	call("POST", accept, `{"version":1,"kind":"TEST","note":"旧版"}`, 409)
	call("POST", accept, `{"version":2,"kind":"CI","note":"通过"}`, 201)
	latest := func() string {
		items := decodeResult[[]struct{ ID json.Number }](test, call("GET", other+"/acceptance", "", 200))
		return items[0].ID.String()
	}
	last := latest()
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"PASS","note":"仅流水线通过"}`, 409)
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Admin"}`, 200)
	session = alice
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"RETURN","note":"无权退回"}`, 403)
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"TEST","note":"只测了成功登录"}`, 201)
	session = bob
	redo := `{"version":2,"lastId":` + latest() + `,"kind":"RETURN","note":"缺少过期覆盖","createTask":true}`
	call("POST", accept, redo, 201)
	call("POST", accept, redo, 409)
	call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"PASS","note":"无新证据"}`, 409)
	call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"MANUAL","note":"过期请求已拦截"}`, 201)
	call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"PASS","note":"核对通过"}`, 201)
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Remove"}`, 200)
	session = alice
	call("GET", other+"/acceptance", "", 404)
	call("GET", other+"/analyses/"+report.ID, "", 404)
}
