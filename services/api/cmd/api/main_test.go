package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"traceplan/api/internal/analysis"
	"traceplan/api/internal/platform/database"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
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
	// 仅搜索被引用需求的标题。未写编号的邮件模板必须通过有效关系才能被找到。
	checkPath := func(kind string, version int) {
		rows := decodeResult[[]struct {
			Code, Via  string
			ViaVersion int
			Relation   struct{ Source, Target, Kind string }
		}](t, call("POST", "/search", `{"q":"邀请链接有效期"}`, 200))
		for _, hit := range rows {
			if hit.Code == "REQ-012" && hit.Via == "REQ-008" && hit.ViaVersion == version && hit.Relation.Kind == kind && hit.Relation.Source == hit.Code && hit.Relation.Target == hit.Via {
				return
			}
		}
		t.Fatalf("缺少有效关系路径 %s v%d %+v", kind, version, rows)
	}
	checkPath("DEPENDS", 3)
	if err := tx.SavePoint("pending_edge").Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec("UPDATE app.relations SET confirmed=false WHERE project_id=? AND source='REQ-012'", project.ID).Error; err != nil {
		t.Fatal(err)
	}
	for _, hit := range decodeResult[[]struct{ Code, Via string }](t, call("POST", "/search", `{"q":"邀请链接有效期"}`, 200)) {
		if hit.Code == "REQ-012" && hit.Via == "REQ-008" {
			t.Fatal("未确认关系参与检索")
		}
	}
	if err := tx.RollbackTo("pending_edge").Error; err != nil {
		t.Fatal(err)
	}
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
	// 在独立保存点内故意占用邮件的下一版快照。发布已经写过主需求后才会失败，借此验证整组回滚。
	if err := tx.SavePoint("snapshot_failure").Error; err != nil {
		t.Fatal(err)
	}
	seed := tx.Exec(`INSERT INTO app.requirement_versions(requirement_id, version, snapshot)
        SELECT r.id,r.version+1,v.snapshot FROM app.requirements r JOIN app.requirement_versions v
        ON v.requirement_id=r.id AND v.version=r.version WHERE r.project_id=? AND r.code='REQ-012'`, project.ID)
	if seed.Error != nil || seed.RowsAffected != 1 {
		t.Fatalf("没有准备好快照冲突 %v", seed.Error)
	}
	countEvents := func() int {
		var n int
		if err := tx.Raw("SELECT count(*) FROM app.outbox WHERE project_id=?", project.ID).Scan(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	initialEvents := countEvents()
	call("POST", approve, `{"expectedVersion":2}`, 500)
	if countEvents() != initialEvents {
		t.Fatal("回滚后残留索引事件")
	}
	rolledBack := read()
	if rolledBack.Cards["REQ-008"].Version != 3 || rolledBack.Cards["REQ-012"].Version != 1 || len(rolledBack.Tasks) != 0 || len(rolledBack.History) != len(data.History) {
		t.Fatal("发布中途失败，当前版本、历史或任务出现部分写入")
	}
	if err := tx.RollbackTo("snapshot_failure").Error; err != nil {
		t.Fatal(err)
	}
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
	if countEvents() != initialEvents+4 {
		t.Fatal("重复审批产生了额外事件")
	}
	checkPath("SOURCE", 4)
	// 将测试事件排到最前，只在回滚事务内模拟一次断线和恢复，不向真实索引写入测试数据。
	if err := tx.Exec("UPDATE app.outbox SET next_attempt='-infinity' WHERE project_id=? AND code='REQ-008' AND version=4", project.ID).Error; err != nil {
		t.Fatal(err)
	}
	offline := errors.New("模拟索引离线")
	var failed requirement.IndexEvent
	ok, err := requirement.DispatchIndex(tx, func(_ context.Context, event requirement.IndexEvent) error { failed = event; return offline })
	if !ok || !errors.Is(err, offline) || failed.Code != "REQ-008" || failed.Version != 4 {
		t.Fatalf("投递失败处理错误 %v %+v", err, failed)
	}
	if !strings.Contains(string(call("GET", "/index-status", "", 200)), "BACKOFF") {
		t.Fatal("未显示退避中的索引")
	}
	call("POST", "/index-status/REQ-008/retry", `{"version":3}`, 409)
	call("POST", "/index-status/REQ-008/retry", `{"version":4}`, 202)
	call("POST", "/index-status/REQ-008/retry", `{"version":4}`, 409)
	result := tx.Exec("UPDATE app.outbox SET next_attempt='-infinity' WHERE id=? AND sent_at IS NULL AND lease_until IS NULL AND next_attempt<=now()", failed.ID)
	if result.Error != nil || result.RowsAffected != 1 {
		t.Fatal("失败后未安排重试")
	}
	ok, err = requirement.DispatchIndex(tx, func(_ context.Context, event requirement.IndexEvent) error {
		if event.ID != failed.ID || event.Attempts != 2 {
			t.Fatal("重试未复用原事件")
		}
		return nil
	})
	if err != nil || !ok {
		t.Fatalf("索引恢复失败 %v", err)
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
	// 重新提交原来的 24 小时提案，必须从当前 12 小时开始计算，不能沿用第一份报告中的 7 天。
	call("POST", "/requirements/REQ-008/analyses", `{"expectedVersion":5,"proposedDescription":"新发邀请链接有效期为 24 小时。"}`, 202)
	if _, err := analysis.ProcessNext(tx); err != nil {
		t.Fatal(err)
	}
	data = read()
	extension := data.Reports[len(data.Reports)-1]
	if extension.Status != "READY" || extension.Base != 5 || !strings.Contains(extension.Groups[0].Changes[0].Before, "12 小时") {
		t.Fatal("重新分析没有读取现行版本")
	}
	for _, item := range extension.Findings {
		if item.Source == "REQ-012" && strings.Contains(item.Reason, "12 小时延长到 24 小时") {
			return
		}
	}
	t.Fatal("缺少延长有效期的依据")
}
