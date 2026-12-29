package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	"traceplan/api/internal/analysis"
	"traceplan/api/internal/knowledge"
	"traceplan/api/internal/platform/database"
	"traceplan/api/internal/project"
	"traceplan/api/internal/workspace"
)

func decodeResult[T any](test *testing.T, body []byte) T {
	test.Helper()
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		test.Fatal(err)
	}
	return value
}

func temporaryKey(test *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	test.Setenv("TRACEPLAN_MODEL_KEY_ENCRYPTION", base64.StdEncoding.EncodeToString(key))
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
	batchKey := "batch-1"
	var session *http.Cookie
	call := func(method, path, body string, status int) []byte {
		test.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", path)
		if strings.HasSuffix(path, "/analyses/batch") {
			req.Header.Set("Idempotency-Key", batchKey)
		}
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
	test.Setenv("TRACEPLAN_MODEL_KEY_ENCRYPTION", "")
	keyBody := `{"provider":"openai","secret":"fake-test-key-1234","expectedVersion":0}`
	call("PUT", "/model-keys", keyBody, 503)
	temporaryKey(test)
	call("PUT", "/model-keys", keyBody, 200)
	call("PUT", "/model-keys", keyBody, 409)
	keyList := call("GET", "/model-keys", "", 200)
	keys := decodeResult[struct {
		Items []struct {
			Version int64
			Mask    string
		}
	}](test, keyList)
	if len(keys.Items) != 1 || keys.Items[0].Mask != "••••1234" || strings.Contains(string(keyList), "fake-test") {
		test.Fatal("密钥脱敏失败")
	}
	keyVersion := keys.Items[0].Version
	call("PUT", "/model-keys", fmt.Sprintf(`{"provider":"openai","secret":"fake-test-key-5678","expectedVersion":%d}`, keyVersion), 200)
	call("DELETE", "/model-keys", fmt.Sprintf(`{"provider":"openai","expectedVersion":%d}`, keyVersion), 409)
	first := decodeResult[project.Summary](test, call("POST", "/projects", `{"name":"甲项目","idea":"创建者的私人目标"}`, 201))
	if !strings.Contains(string(call("GET", "/projects/"+first.Code+"/interview", "", 200)), "创建者的私人目标") {
		test.Fatal("初始访谈丢失")
	}
	if strings.Contains(string(call("GET", "/projects/"+first.Code, "", 200)), "创建者的私人目标") {
		test.Fatal("私人目标泄漏到项目详情")
	}
	path := "/projects/" + first.Code
	call("POST", path+"/requirements", `{"title":"甲","description":"甲的私有草稿"}`, 201)
	call("POST", "/auth/register", `{"email":"bob@example.test","password":"test-account"}`, 200)
	bob := session
	if strings.Contains(string(call("GET", "/model-keys", "", 200)), "5678") {
		test.Fatal("密钥跨账号可见")
	}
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
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Admin","expectedVersion":1}`, 409)
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Viewer","expectedVersion":2}`, 200)
	if events := string(call("GET", path+"/members/history", "", 200)); strings.Count(events, `"subject":"bob@example.test"`) != 1 || !strings.Contains(events, `"actor":"alice@example.test"`) {
		test.Fatal("授权历史错误", events)
	}
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Member"}`, 200)
	call("POST", path+"/tasks", `{"title":"仅甲可见","status":"待处理","priority":"高","assignee":"bob@example.test"}`, 201)
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Viewer"}`, 200)
	session = bob
	call("GET", path+"/index-status", "", 403)
	call("GET", path+"/members/history", "", 403)
	call("POST", path+"/search", `{"q":"查看者只读检索"}`, 200)
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "仅甲可见") {
		test.Fatal("跨项目待办缺少分配给我的任务")
	}
	for _, notice := range decodeResult[[]workspace.Item](test, call("GET", "/inbox", "", 200)) {
		if notice.Title != "仅甲可见" {
			continue
		}
		body := fmt.Sprintf(`{"project":"%s","kind":"TASK","id":"%s","revision":"%s"}`, notice.Project, notice.ID, notice.Revision)
		call("PUT", "/inbox", strings.Replace(body, notice.Revision, "old", 1), 409)
		call("PUT", "/inbox", body, 200)
		if !strings.Contains(string(call("GET", "/inbox", "", 200)), `"read":true`) {
			test.Fatal("已读未保存")
		}
		session = alice
		call("PUT", "/inbox", body, 409)
		session = bob
	}
	if decodeResult[project.Card](test, call("GET", path+cardPath, "", 200)).Title != "甲" {
		test.Fatal("同编号读取串项目")
	}
	call("PATCH", path+cardPath, `{"description":"越权"}`, 403)
	rich := `{"title":"引用","formatVersion":1,"content":{"type":"doc","content":[{"type":"requirementBlock","attrs":{"requirementId":"REQ-008"}}]}}`
	call("POST", path+"/documents", rich, 403)
	call("POST", path+"/documents/selection", `{"action":"extract","text":"正文"}`, 403)
	session = alice
	call("POST", path+"/documents/selection", `{"action":"publish","text":"正文"}`, 400)
	call("POST", path+"/documents/selection", `{"action":"extract","text":" "}`, 400)
	preview := string(call("POST", path+"/documents/selection", `{"action":"extract","text":"限制重试。验收标准：最多三次"}`, 200))
	if !strings.Contains(preview, `"acceptanceCriteria":["最多三次。"]`) {
		test.Fatal("选区提取没有返回原文中的验收条件")
	}
	// 即使后来升为管理员，成员也不能从项目响应或编辑接口读取私人文档。
	docs := path + "/documents"
	// 编号存在于演示项目，却不属于当前项目。
	call("POST", docs, rich, 400)
	// 新格式保存后旧客户端即使有正确版本号，也不应丢掉卡片节点。
	upgraded := decodeResult[struct{ ID int64 }](test, call("POST", docs, strings.Replace(strings.Replace(rich, "REQ-008", "REQ-001", 1), `"title":"引用"`, `"title":"引用","visibility":"PRIVATE"`, 1), 201))
	upgradedPath := fmt.Sprintf("%s/%d", docs, upgraded.ID)
	call("PATCH", upgradedPath, `{"title":"覆盖","body":"纯文本","expectedVersion":1}`, 409)
	if !strings.Contains(string(call("GET", upgradedPath+"/versions", "", 200)), "requirementBlock") {
		test.Fatal("降级请求覆盖了富文本快照")
	}
	createDoc := func(scope, extra string) string {
		result := decodeResult[struct{ ID int64 }](test, call("POST", docs, `{"title":"`+scope+`","body":"受限正文 [REQ-001]","visibility":"`+scope+`"`+extra+`}`, 201))
		return fmt.Sprintf("%s/%d", docs, result.ID)
	}
	privateDoc := createDoc("PRIVATE", "")
	privateComments := privateDoc + "/comments"
	annotation := `{"version":1,"start":2,"quote":"正文","message":"私人批注"}`
	call("POST", privateComments, strings.Replace(annotation, `"start":2`, `"start":1`, 1), 409)
	commentID := decodeResult[struct{ ID int64 }](test, call("POST", privateComments, annotation, 201)).ID
	thread := fmt.Sprintf("%s/%d/events", privateComments, commentID)
	reply := `{"version":1,"expectedRevision":1,"action":"REPLY","message":"已复核私人原文"}`
	call("POST", thread, `{"version":1,"expectedRevision":1,"action":"REPLY","message":" "}`, 400)
	call("POST", thread, reply, 201)
	call("POST", thread, reply, 409)
	call("POST", thread, `{"version":1,"expectedRevision":2,"action":"RESOLVE"}`, 201)
	call("POST", thread, `{"version":1,"expectedRevision":3,"action":"REPLY","message":"已解决后不能直接回复"}`, 409)
	call("POST", thread, `{"version":1,"expectedRevision":3,"action":"REOPEN"}`, 201)
	threadLog := string(call("GET", privateComments+"?version=1", "", 200))
	if strings.Count(threadLog, "已复核私人原文") != 1 || !strings.Contains(threadLog, `"resolved":false`) || !strings.Contains(threadLog, "REOPEN") {
		test.Fatal("批注讨论记录或状态错误", threadLog)
	}
	if !strings.Contains(string(call("GET", privateComments+"?version=1", "", 200)), "私人批注") {
		test.Fatal("作者看不到自己的批注")
	}
	chat := path + "/conversations"
	docCode := "DOC-" + strings.TrimPrefix(privateDoc, docs+"/")
	message := `{"audience":"personal","question":"仅自己可见","sources":[{"code":"` + docCode + `","version":1}]}`
	call("POST", chat, message, 201)
	if !strings.Contains(string(call("GET", chat+"?audience=personal", "", 200)), "仅自己可见") {
		test.Fatal("未保存个人问答")
	}
	share := strings.Replace(message, `"personal"`, `"project","confirmed":true`, 1)
	call("POST", chat, share, 409)
	if !strings.Contains(string(call("GET", path+"/search?q=PRIVATE&audience=supplement", "", 200)), "PRIVATE") {
		test.Fatal("本人未得到私人补充")
	}
	if string(call("GET", path+"/search?q=PRIVATE&audience=project", "", 200)) != "[]" {
		test.Fatal("项目回答包含私人资料")
	}
	call("GET", path+"/search?q=PRIVATE&audience=unknown", "", 400)
	createDoc("MANAGERS", "")
	sharedDoc := createDoc("SELECTED", `,"readers":["bob@example.test"]`)
	direct := strings.Replace(share, `"project"`, `"selected","recipients":["bob@example.test"]`, 1)
	call("POST", chat, direct, 409)
	call("POST", path+"/search", `{"q":"私人","audience":"selected","recipients":["unknown@example.test"]}`, 400)
	sharedCode := "DOC-" + strings.TrimPrefix(sharedDoc, docs+"/")
	direct = strings.Replace(strings.Replace(direct, docCode, sharedCode, 1), "仅自己可见", "指定成员提问", 1)
	call("POST", chat, direct, 201)
	call("PATCH", sharedDoc, `{"expectedVersion":1,"title":"错误覆盖","body":"公开","visibility":"SELECTED","readers":["unknown@example.test"]}`, 400)
	session = bob
	visibleDocs := func() []project.Document {
		return decodeResult[project.Project](test, call("GET", path, "", 200)).Documents
	}
	graphURL := path + "/relations/REQ-001?version=1"
	graph := string(call("GET", graphURL, "", 200))
	if !strings.Contains(graph, "SELECTED") || strings.Contains(graph, "PRIVATE") || strings.Contains(graph, "MANAGERS") {
		test.Fatal("图谱未按当前成员范围过滤引用")
	}
	call("GET", path+"/relations/REQ-001?version=999", "", 404)
	call("GET", path+"/relations/REQ-001?version=0", "", 400)
	if items := visibleDocs(); len(items) != 1 || items[0].Title != "SELECTED" || len(items[0].Readers) > 0 || items[0].Manage {
		test.Fatal("指定成员看到不应公开的文档或名单")
	}
	if !strings.Contains(string(call("GET", chat+"?audience=selected", "", 200)), "指定成员提问") {
		test.Fatal("指定成员未读到授权问答")
	}
	session = alice
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Admin"}`, 200)
	session = bob
	if len(visibleDocs()) != 2 {
		test.Fatal("管理员可见范围错误")
	}
	changeDoc := `{"expectedVersion":1,"title":"尝试修改","body":"修改"}`
	call("PATCH", privateDoc, changeDoc, 404)
	call("GET", privateDoc+"/versions", "", 404)
	if string(call("GET", chat+"?audience=personal", "", 200)) != "[]" {
		test.Fatal("管理员看到了他人的私人记录")
	}
	if strings.Contains(string(call("GET", path+"/search?q=PRIVATE", "", 200)), "PRIVATE") {
		test.Fatal("私人文档被管理员搜到")
	}
	if !strings.Contains(string(call("GET", path+"/search?q=SELECTED", "", 200)), "SELECTED") {
		test.Fatal("指定文档未进入搜索范围")
	}
	call("PATCH", sharedDoc, changeDoc, 403)
	session = alice
	call("PATCH", privateDoc, `{"expectedVersion":1,"title":"公开摘要","body":"只公开这一句","visibility":"PROJECT"}`, 200)
	call("POST", privateComments, annotation, 409)
	call("POST", thread, `{"version":1,"expectedRevision":4,"action":"RESOLVE"}`, 409)
	publicID := decodeResult[struct{ ID int64 }](test, call("POST", privateComments, `{"version":2,"start":1,"quote":"公开","message":"公开讨论"}`, 201)).ID
	publicThread := fmt.Sprintf("%s/%d/events", privateComments, publicID)
	publicReply := `{"version":2,"expectedRevision":1,"action":"REPLY","message":"公开范围内的回复"}`
	share = strings.ReplaceAll(strings.Replace(share, "仅自己可见", "公开问题", 1), `"version":1`, `"version":2`)
	call("POST", chat, strings.Replace(share, "true", "false", 1), 400)
	call("POST", chat, share, 201)
	if !strings.Contains(string(call("GET", path+"/search?q=公开摘要&audience=project", "", 200)), "公开摘要") {
		test.Fatal("项目回答缺少公开摘要")
	}
	if !strings.Contains(string(call("GET", privateDoc+"/versions", "", 200)), "PRIVATE") {
		test.Fatal("作者无法读取历史快照")
	}
	session = bob
	history := string(call("GET", privateDoc+"/versions", "", 200))
	call("POST", thread, publicReply, 409)
	call("POST", publicThread, publicReply, 201)
	session = alice
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Viewer"}`, 200)
	session = bob
	resolve := `{"version":2,"expectedRevision":2,"action":"RESOLVE"}`
	call("POST", publicThread, resolve, 403)
	if !strings.Contains(string(call("GET", privateComments+"?version=2", "", 200)), "公开范围内的回复") {
		test.Fatal("只读成员看不到已获授权的批注回复")
	}
	session = alice
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Member"}`, 200)
	session = bob
	if string(call("GET", privateComments+"?version=1", "", 200)) != "[]" || !strings.Contains(string(call("GET", privateComments+"?version=2", "", 200)), "公开讨论") {
		test.Fatal("扩大文档授权后批注范围错误")
	}
	if !strings.Contains(string(call("GET", chat+"?audience=project", "", 200)), "公开问题") {
		test.Fatal("项目成员看不到公开问答")
	}
	if strings.Contains(history, "PRIVATE") || !strings.Contains(history, "公开摘要") {
		test.Fatal("扩大范围泄露旧版本")
	}
	session = alice
	call("PATCH", privateDoc, `{"expectedVersion":2,"title":"再次收回","body":"仅本人","visibility":"PRIVATE"}`, 200)
	session = bob
	call("POST", publicThread, resolve, 409)
	if string(call("GET", privateComments+"?version=2", "", 200)) != "[]" {
		test.Fatal("收回文档授权后仍可见旧批注")
	}
	if string(call("GET", chat+"?audience=project", "", 200)) != "[]" {
		test.Fatal("撤权后项目记录仍可见")
	}
	call("GET", privateDoc+"/versions", "", 404)
	session = alice
	memberVersion := decodeResult[[]struct{ Version int }](test, call("GET", path+"/members", "", 200))[0].Version
	handoff := fmt.Sprintf(`{"email":"bob@example.test","role":"Remove","expectedVersion":%d,"successor":"alice@example.test"`, memberVersion)
	call("POST", path+"/members", handoff+`,"tasks":[]}`, 409)
	originalTasks := decodeResult[project.Project](test, call("GET", path, "", 200)).Tasks
	var assigned project.Task
	for _, task := range originalTasks {
		if task.Title == "仅甲可见" {
			assigned = task
		}
	}
	call("POST", path+"/members", handoff+fmt.Sprintf(`,"tasks":[{"id":%d,"version":%d}]}`, assigned.ID, assigned.Version), 200)
	if !strings.Contains(string(call("GET", path+"/members/history", "", 200)), `"handedOff":1`) {
		test.Fatal("缺少任务交接历史")
	}
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "仅甲可见") {
		test.Fatal("接手人没有收到待办")
	}
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Member"}`, 200)
	session = bob
	if len(visibleDocs()) != 0 {
		test.Fatal("重新加入恢复了已撤销的文档授权")
	}
	if !strings.Contains(string(call("GET", graphURL, "", 200)), `"documents":[]`) {
		test.Fatal("图谱泄露已撤权文档")
	}
	if string(call("GET", chat+"?audience=selected", "", 200)) != "[]" {
		test.Fatal("重新加入恢复了旧会话授权")
	}
	session = alice
	call("POST", path+"/members", `{"email":"bob@example.test","role":"Remove"}`, 200)
	session = bob
	call("GET", path+cardPath+"?version=1", "", 404)
	call("POST", publicThread, resolve, 404)
	call("GET", graphURL, "", 404)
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
	for _, code := range []string{"REQ-001", "REQ-002"} {
		links := decodeResult[struct{ Relations []knowledge.Relation }](test, call("GET", other+"/relations/"+code+"?version=2", "", 200)).Relations
		if len(links) != 1 || links[0].Source != "REQ-002" || links[0].Target != "REQ-001" || links[0].SourceVersion != 2 || links[0].TargetVersion != 2 || !links[0].Confirmed || links[0].Historical {
			test.Fatalf("双向查询没有返回正确的有向边 %+v", links)
		}
		if !strings.Contains(string(call("GET", other+"/relations/"+code+"?version=1", "", 200)), `"relations":[]`) {
			test.Fatal("草稿历史混入了新关系")
		}
	}
	if len(report.Findings) != 1 || report.Findings[0].Quote != "乙的私有草稿" || report.Findings[0].Version != 2 || !strings.Contains(report.Findings[0].Reason, "新增引用") {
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
	checkInbox := func(detail string) {
		test.Helper()
		if !strings.Contains(string(call("GET", "/inbox", "", 200)), proposal.AnalysisID+" · G-1 · "+detail) {
			test.Fatalf("工作台未显示本次报告的处理进度 %s", detail)
		}
	}
	checkInbox("2 项待答 · 1 条需求")
	// 另一个标签页修改送审草稿后，待答问题也要失效，不能留在工作台。
	if err := tx.SavePoint("edit_waiting").Error; err != nil {
		test.Fatal(err)
	}
	call("PATCH", other+"/requirements/REQ-006", `{"expectedVersion":1,"description":"调整后的额度规则"}`, 200)
	call("POST", change+"/answers", `{"expectedVersion":1,"questionId":"review-REQ-004","answer":"旧问题"}`, 409)
	if strings.Contains(string(call("GET", "/inbox", "", 200)), proposal.AnalysisID+" · G-1") {
		test.Fatal("过期问题仍然出现在待办")
	}
	if err := tx.RollbackTo("edit_waiting").Error; err != nil {
		test.Fatal(err)
	}
	call("POST", change+"/answers", `{"expectedVersion":1,"questionId":"review-REQ-004","answer":"旧客户保留原额度"}`, 202)
	checkInbox("1 项待答 · 1 条需求")
	call("POST", change+"/groups/G-1/approve", `{"expectedVersion":2}`, 409)
	call("POST", change+"/answers", `{"expectedVersion":2,"questionId":"review-REQ-004","answer":"重复答复"}`, 400)
	call("POST", change+"/answers", `{"expectedVersion":2,"questionId":"review-REQ-005","answer":"新额度只适用于新签约客户"}`, 202)
	checkInbox("1 条需求")
	call("POST", change+"/groups/G-1/approve", `{"expectedVersion":3}`, 200)
	final := decodeResult[project.Report](test, call("GET", change, "", 200))
	if len(final.Findings) != 2 || final.Findings[0].Reviewer != "bob@example.test" || len(final.Groups[0].Changes) != 1 {
		test.Fatal("处理决定或变更范围错误")
	}
	// CI 成功但没有覆盖当前标准时，负责人也不能一键通过。
	accept := other + cardPath + "/acceptance"
	checkSummary := func(expected string) {
		test.Helper()
		body := string(call("GET", accept+"/summary?version=2", "", 200))
		if !strings.Contains(body, `"signal":"`+expected+`"`) || strings.Contains(body, "github.com") || strings.Contains(body, "example.test") {
			test.Fatalf("验收汇总预期 %s，实际 %s", expected, body)
		}
	}
	call("GET", accept+"/summary?version=1", "", 409)
	checkSummary("EMPTY")
	call("POST", accept, `{"version":1,"kind":"TEST","note":"旧版"}`, 409)
	usageURL := other + "/model-usage"
	callsURL := usageURL + "/calls?month=" + time.Now().UTC().Format("2006-01")
	call("GET", callsURL+"&before=bad", "", 400)
	if records := string(call("GET", callsURL, "", 200)); !strings.Contains(records, `"attempt":1`) || !strings.Contains(records, `"report":"A-`) || strings.Contains(records, "example.test") {
		test.Fatal("调用记录未关联报告或泄漏成员资料", records)
	}
	budgetURL := usageURL + "/budget"
	currentMonth := time.Now().UTC().Format("2006-01")
	call("PUT", budgetURL, fmt.Sprintf(`{"month":"%s","limitCents":100,"warnPercent":80,"expectedVersion":0}`, currentMonth), 200)
	if err := tx.Exec(`INSERT INTO app.model_usage(project_id,task,model,payer,cost_micros,duration_ms,outcome)
	SELECT id,'analyze','test-only','FREE',800000,1,'OK' FROM app.projects WHERE 'P-'||number=?`, second.Code).Error; err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "本月费用达到预警线") {
		test.Fatal("到达预警线未提醒")
	}
	session = alice
	if strings.Contains(string(call("GET", "/inbox", "", 200)), "本月费用达到预警线") {
		test.Fatal("预算外泄")
	}
	session = bob
	call("PUT", budgetURL, fmt.Sprintf(`{"month":"%s","limitCents":80,"warnPercent":80,"expectedVersion":1}`, currentMonth), 200)
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "本月付费额度已用尽") {
		test.Fatal("用尽未提醒")
	}
	call("PUT", budgetURL, fmt.Sprintf(`{"month":"%s","limitCents":200,"warnPercent":80,"expectedVersion":2}`, currentMonth), 200)
	if strings.Contains(string(call("GET", "/inbox", "", 200)), `"kind":"BUDGET"`) {
		test.Fatal("调整后仍提示预算耗尽")
	}
	var projectUUID string
	if err := tx.Raw("SELECT id FROM app.projects WHERE 'P-'||number=?", second.Code).Scan(&projectUUID).Error; err != nil {
		test.Fatal(err)
	}
	billing := tx.WithContext(project.WithID(context.Background(), projectUUID))
	hold := workspace.Reservation{RequestID: "usage-1", Task: "analyze", Model: "test-only", Payer: "PROJECT", CeilingMicros: 1200000}
	if created, err := workspace.Reserve(billing, hold); !created || err != nil {
		test.Fatal("未能预留", err)
	}
	if created, err := workspace.Reserve(billing, hold); created || err != nil {
		test.Fatal("重复预留", err)
	}
	if body := string(call("GET", usageURL, "", 200)); !strings.Contains(body, `"reservedMicros":1200000`) || !strings.Contains(body, `"requestId":"usage-1"`) {
		test.Fatal("预留金额没有显示")
	}
	hold.RequestID = "usage-2"
	if _, err := workspace.Reserve(billing, hold); err != workspace.ErrBudget {
		test.Fatal("超额未拒绝", err)
	}
	charge := &workspace.Charge{CostMicros: 200000, DurationMS: 1, Outcome: "OK"}
	for range 2 {
		if err := workspace.Settle(billing, "usage-1", charge); err != nil {
			test.Fatal("重复结算不一致", err)
		}
	}
	if !strings.Contains(string(call("GET", usageURL, "", 200)), `"remainingMicros":1000000`) {
		test.Fatal("结算后余额错误")
	}
	hold.CeilingMicros = 1000000
	if created, err := workspace.Reserve(billing, hold); !created || err != nil {
		test.Fatal("结算差额不能再用", err)
	}
	if err := workspace.Settle(billing, hold.RequestID, nil); err != nil {
		test.Fatal(err)
	}
	if err := workspace.Settle(billing, hold.RequestID, charge); err != workspace.ErrReservation {
		test.Fatal("已释放金额重复结算")
	}
	if err := tx.Exec(`INSERT INTO app.model_usage(project_id,task,model,payer,cost_micros,duration_ms,outcome,created_at)
	SELECT p.id,'analyze','local-rules','FREE',0,1,CASE WHEN n=1 THEN 'TIMEOUT' ELSE 'OK' END,
	'2001-02-01T00:00:00Z'::timestamptz+n*interval '1 day'
	FROM app.projects p CROSS JOIN generate_series(0,28) n WHERE 'P-'||p.number=?`, second.Code).Error; err != nil {
		test.Fatal(err)
	}
	type usagePage struct {
		Items []struct {
			ID      int64
			Outcome string
		}
		NextBefore int64
	}
	feb := usageURL + "/calls?month=2001-02"
	firstCalls := decodeResult[usagePage](test, call("GET", feb, "", 200))
	if len(firstCalls.Items) != 25 || firstCalls.NextBefore != firstCalls.Items[24].ID {
		test.Fatal("调用记录翻页起点错误")
	}
	lastCalls := decodeResult[usagePage](test, call("GET", fmt.Sprintf("%s&before=%d", feb, firstCalls.NextBefore), "", 200))
	if len(lastCalls.Items) != 3 || lastCalls.NextBefore != 0 || lastCalls.Items[0].ID >= firstCalls.NextBefore {
		test.Fatal("跨月或分页记录重复")
	}
	failures := decodeResult[usagePage](test, call("GET", feb+"&failed=true", "", 200))
	if len(failures.Items) != 1 || failures.Items[0].Outcome != "TIMEOUT" {
		test.Fatal("未按失败状态筛选")
	}
	budgetBody := `{"month":"2001-01","limitCents":15000,"warnPercent":80,"expectedVersion":0}`
	call("PUT", budgetURL, strings.Replace(budgetBody, "80", "101", 1), 400)
	call("PUT", budgetURL, budgetBody, 200)
	call("PUT", budgetURL, budgetBody, 409)
	if totals := string(call("GET", usageURL+"?month=2001-01", "", 200)); !strings.Contains(totals, `"remainingMicros":150000000`) || !strings.Contains(totals, `"state":"NORMAL"`) {
		test.Fatal("预算金额换算错误", totals)
	}
	call("PUT", budgetURL, `{"month":"2001-01","limitCents":0,"warnPercent":80,"expectedVersion":1}`, 200)
	if !strings.Contains(string(call("GET", usageURL+"?month=2001-01", "", 200)), `"state":"EXHAUSTED"`) {
		test.Fatal("零预算应显示无可用额度")
	}
	call("GET", usageURL+"?month=2026-13", "", 400)
	if !strings.Contains(string(call("GET", usageURL+"?month=2001-01", "", 200)), `"items":[]`) {
		test.Fatal("用量统计月份范围错误")
	}
	usage := string(call("GET", usageURL, "", 200))
	if !strings.Contains(usage, `"task":"acceptance/summary"`) || !strings.Contains(usage, `"costMicros":0`) || strings.Contains(usage, "乙的私有草稿") {
		test.Fatal("验收用量错误", usage)
	}
	session = alice
	if strings.Contains(string(call("GET", path+"/model-usage", "", 200)), `"task":"acceptance/summary"`) {
		test.Fatal("用量跨项目泄露")
	}
	session = bob
	call("POST", accept, `{"version":2,"kind":"CI","note":"通过"}`, 201)
	latest := func() string {
		items := decodeResult[[]struct{ ID json.Number }](test, call("GET", other+"/acceptance", "", 200))
		return items[0].ID.String()
	}
	last := latest()
	ci := func(number, outcome string) {
		call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"CI","note":"联调状态","outcome":"`+outcome+`","pullUrl":"https://github.com/demo/test/pull/`+number+`"}`, 201)
	}
	ci("9", "FAILURE")
	ci("10", "SUCCESS")
	checkSummary("FAILED_CHECK")
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "pull/9") {
		test.Fatal("其他 PR 清除了失败提醒")
	}
	ci("9", "SUCCESS")
	checkSummary("CI_ONLY")
	merge := mergeDelivery(test, tx, second.Code)
	merge("first", 42, 9, false, 401)
	merge("first", 43, 9, true, 403)
	merge("first", 42, 9, true, 204)
	merge("first", 42, 9, true, 204)
	merge("another", 42, 9, true, 204)
	merge("early", 42, 12, true, 204)
	checkMerges := func(want int) {
		test.Helper()
		for _, endpoint := range []string{other + "/acceptance", "/inbox"} {
			body := string(call("GET", endpoint, "", 200))
			if strings.Count(body, `"kind":"MERGE"`) != want {
				test.Fatalf("合并记录条数错误 %s %s", endpoint, body)
			}
		}
	}
	checkMerges(1)
	ci("12", "SUCCESS")
	checkMerges(2)
	checkSummary("CI_ONLY")
	checkRun := checkDelivery(test, tx, second.Code, 9)
	beforeCheck := latest()
	checkRun(21, "build", "a", "failure")
	if body := string(call("POST", accept, `{"version":2,"lastId":`+beforeCheck+`,"kind":"RETURN","note":"过期操作","createTask":true}`, 409)); !strings.Contains(body, `"STALE"`) {
		test.Fatal("自动检查到达后仍能提交旧验收决定")
	}
	checkRun(21, "build", "a", "failure")
	checkRun(22, "lint", "a", "success")
	checkRun(23, "build", "b", "success")
	checkSummary("FAILED_CHECK")
	checkRun(24, "build", "a", "success")
	checkRun(20, "build", "a", "failure")
	checkSummary("CI_ONLY")
	if body := string(call("GET", other+"/acceptance", "", 200)); strings.Count(body, `"checkKey"`) != 4 {
		test.Fatal("检查事件重复或丢失", body)
	}
	call("POST", accept, `{"version":2,"kind":"MERGE","note":"手工事件"}`, 400)
	for _, item := range decodeResult[[]struct{ Kind, Detail string }](test, call("GET", "/inbox", "", 200)) {
		if item.Kind == "CI" && strings.Contains(item.Detail, "pull/9") {
			test.Fatal("CI 恢复后仍有失败提醒")
		}
	}
	last = latest()
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"PASS","note":"仅流水线通过"}`, 409)
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"TEST","note":"测试","pullUrl":"https://example.test/pull/7"}`, 400)
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"TEST","note":"不覆盖","outcome":"FAILURE","pullUrl":"https://github.com/demo/test/pull/7"}`, 201)
	last = latest()
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"PASS","note":"只有失败记录"}`, 409)
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"CI","note":"成功","outcome":"SUCCESS","pullUrl":"https://github.com/demo/test/pull/8"}`, 201)
	last = latest()
	evidence := string(call("GET", other+"/acceptance", "", 200))
	if !strings.Contains(evidence, "pull/7") || !strings.Contains(evidence, "pull/8") {
		test.Fatal("多 PR 证据未保留")
	}
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Admin"}`, 200)
	session = alice
	call("GET", usageURL, "", 403)
	call("GET", callsURL, "", 403)
	call("PUT", budgetURL, budgetBody, 403)
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"RETURN","note":"无权退回"}`, 403)
	call("POST", accept, `{"version":2,"lastId":`+last+`,"kind":"TEST","note":"只测了成功登录"}`, 201)
	session = bob
	ci("11", "FAILURE")
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "pull/11") {
		test.Fatal("本轮 CI 失败未提醒")
	}
	redo := `{"version":2,"lastId":` + latest() + `,"kind":"RETURN","note":"缺少过期覆盖","createTask":true}`
	call("POST", accept, redo, 201)
	if strings.Contains(string(call("GET", "/inbox", "", 200)), `"kind":"MERGE"`) {
		test.Fatal("退回后仍展示待验收合并提醒")
	}
	if strings.Contains(string(call("GET", "/inbox", "", 200)), "pull/11") {
		test.Fatal("退回后仍然展示上一轮的失败提醒")
	}
	checkSummary("EMPTY")
	call("POST", accept, redo, 409)
	ci("9", "SUCCESS")
	checkSummary("CI_ONLY")
	if body := string(call("GET", other+"/acceptance", "", 200)); strings.Count(body, `"checkKey"`) != 4 {
		test.Fatal("退回后重复关联带入上一轮检查")
	}
	call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"PASS","note":"无新证据"}`, 409)
	for _, outcome := range []string{"SUCCESS", "FAILURE", "UNKNOWN"} {
		call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"TEST","note":"复测","pullUrl":"https://github.com/demo/test/pull/7","outcome":"`+outcome+`"}`, 201)
		if outcome != "SUCCESS" {
			call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"PASS","note":"不能沿用旧成功"}`, 409)
		}
	}
	call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"MANUAL","note":"过期请求已拦截"}`, 201)
	progress := func(want string, passed int) {
		test.Helper()
		card := decodeResult[project.Card](test, call("GET", other+cardPath, "", 200))
		if card.Delivery != want || card.Passed != passed || card.Status != "CONFIRMED" || card.Version != 2 {
			test.Fatalf("需求进度错误 %+v", card)
		}
	}
	progress("IN_PROGRESS", 0)
	call("POST", accept, `{"version":2,"lastId":`+latest()+`,"kind":"PASS","note":"核对通过"}`, 201)
	progress("COMPLETED", 1)
	ci("7", "FAILURE")
	progress("IN_PROGRESS", 0)
	// 第三条需求通过 REQ-002 间接引用 REQ-001。仅提示复核，不扩大执行范围。
	call("POST", other+"/requirements", `{"title":"间接关联","description":"参考 [REQ-002]"}`, 201)
	publish("REQ-007", "参考 [REQ-002]")
	check := func(code, text string) project.Report {
		job := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/"+code+"/analyses", `{"expectedVersion":2,"proposedDescription":"`+text+`"}`, 202))
		if processed, err := analysis.ProcessNext(tx); err != nil || !processed {
			test.Fatalf("领取分析失败 %v", err)
		}
		return decodeResult[project.Report](test, call("GET", other+"/analyses/"+job.AnalysisID, "", 200))
	}
	// 选用没有直接文字引用的两端，验证关系的状态与报告、审批范围各自独立。
	if err := tx.SavePoint("manual_review").Error; err != nil {
		test.Fatal(err)
	}
	connections := other + "/relations"
	proposalBody := `{"source":"REQ-001","sourceVersion":2,"target":"REQ-007","targetVersion":2,"kind":"CONTAINS","evidence":"关联范围已核对"}`
	call("POST", connections, strings.Replace(proposalBody, "REQ-007", "REQ-001", 1), 400)
	call("POST", connections, strings.Replace(proposalBody, `"targetVersion":2`, `"targetVersion":1`, 1), 409)
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Viewer"}`, 200)
	session = alice
	call("POST", connections, proposalBody, 403)
	session = bob
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Member"}`, 200)
	proposeLink := func() string {
		session = alice
		id := decodeResult[struct{ ID int64 }](test, call("POST", connections, proposalBody, 201)).ID
		url := fmt.Sprintf("%s/%d/review", connections, id)
		call("POST", url, `{"action":"CONFIRM"}`, 403)
		session = bob
		return url
	}
	firstURL := proposeLink()
	call("POST", connections, proposalBody, 409)
	call("POST", firstURL, `{"action":"REJECT"}`, 400)
	call("POST", firstURL, `{"action":"REJECT","reason":"需补充"}`, 200)
	secondURL := proposeLink()
	call("POST", firstURL, `{"action":"CONFIRM"}`, 409)
	before := check("REQ-007", "独立说明")
	independent := check("REQ-004", "调整额度说明")
	if len(before.Findings) != 1 || before.Findings[0].Source != "REQ-002" {
		test.Fatalf("未确认关系影响了分析 %+v", before)
	}
	call("POST", secondURL, `{"action":"CONFIRM"}`, 200)
	call("POST", secondURL, `{"action":"CONFIRM"}`, 409)
	assertStale := func(id string) {
		staleReport := decodeResult[project.Report](test, call("GET", other+"/analyses/"+id, "", 200))
		if staleReport.Status != "STALE" || staleReport.Groups[0].Status != "STALE" {
			test.Fatalf("关系变化没有使旧报告失效 %+v", staleReport)
		}
	}
	assertStale(before.ID)
	linked := check("REQ-007", "独立说明")
	if len(linked.Findings) != 2 || len(linked.Groups[0].Changes) != 1 || !strings.Contains(fmt.Sprint(linked.Findings), "包含关系 REQ-001 v2 → REQ-007 v2") {
		test.Fatalf("正式关系没有正确参与分析 %+v", linked)
	}
	call("POST", secondURL, `{"action":"RETIRE","reason":"关联已取消"}`, 200)
	assertStale(linked.ID)
	stillReady := decodeResult[project.Report](test, call("GET", other+"/analyses/"+independent.ID, "", 200))
	if stillReady.Status != "READY" || stillReady.KnowledgeRevision != independent.KnowledgeRevision || stillReady.CheckedRevision != independent.KnowledgeRevision+2 {
		test.Fatalf("无关人工关系影响独立提案 %+v", stillReady)
	}
	if err := tx.SavePoint("independent_approval").Error; err != nil {
		test.Fatal(err)
	}
	call("POST", other+"/analyses/"+independent.ID+"/groups/G-1/approve", `{"expectedVersion":1}`, 200)
	if err := tx.RollbackTo("independent_approval").Error; err != nil {
		test.Fatal(err)
	}
	changesSince := func(reportID string) string {
		return string(call("GET", other+"/analyses/"+reportID+"/revisions", "", 200))
	}
	if log := changesSince(before.ID); !strings.Contains(log, `"action":"CONFIRM"`) || !strings.Contains(log, `"action":"RETIRE"`) || strings.Contains(log, "关联范围已核对") {
		test.Fatal("人工关系修订历史错误", log)
	}
	if log := changesSince(linked.ID); strings.Contains(log, `"action":"CONFIRM"`) || !strings.Contains(log, `"action":"RETIRE"`) {
		test.Fatal("修订起点错误", log)
	}
	revisions := other + "/analyses/" + linked.ID + "/revisions"
	call("GET", revisions+"?before=0", "", 400)
	call("GET", revisions+"?before=abc", "", 400)
	if err := tx.SavePoint("revision_pages").Error; err != nil {
		test.Fatal(err)
	}
	// 复制当前项目的最后一条历史事件，跨过 50 条分页边界。翻页前追加一条新事件。
	addEvents := func(count int) {
		test.Helper()
		if err := tx.Exec(`WITH p AS (
            UPDATE app.projects SET knowledge_revision=knowledge_revision+? WHERE 'P-'||number=? RETURNING id,knowledge_revision
          ) INSERT INTO app.knowledge_changes(project_id,revision,action,relation_id)
          SELECT p.id,c.revision+n,c.action,c.relation_id FROM p JOIN app.knowledge_changes c
          ON c.project_id=p.id AND c.revision=p.knowledge_revision-?
          CROSS JOIN generate_series(1,?::int) n`, count, second.Code, count, count).Error; err != nil {
			test.Fatal(err)
		}
	}
	type revisionPage struct {
		NextBefore int64
		Incomplete bool
		Items      []struct{ Revision int64 }
	}
	addEvents(50)
	page := decodeResult[revisionPage](test, call("GET", revisions, "", 200))
	if len(page.Items) != 50 || page.NextBefore != page.Items[49].Revision || !page.Incomplete {
		test.Fatal("第一页没有正确截断修订记录")
	}
	addEvents(1)
	tail := decodeResult[revisionPage](test, call("GET", fmt.Sprintf("%s?before=%d", revisions, page.NextBefore), "", 200))
	if len(tail.Items) != 1 || tail.Items[0].Revision != page.NextBefore-1 || tail.Incomplete || tail.NextBefore != 0 {
		test.Fatal("追加修订后分页重复或漏掉旧记录")
	}
	if err := tx.RollbackTo("revision_pages").Error; err != nil {
		test.Fatal(err)
	}
	if after := check("REQ-007", "独立说明"); len(after.Findings) != 1 {
		test.Fatalf("停用后仍然影响分析 %+v", after)
	}
	linkHistory := string(call("GET", connections+"/REQ-007?version=2", "", 200))
	if !strings.Contains(linkHistory, "关联已取消") || !strings.Contains(linkHistory, "需补充") || !strings.Contains(linkHistory, `"proposer":"alice@example.test"`) {
		test.Fatal("人工关系历史不完整", linkHistory)
	}
	if err := tx.RollbackTo("manual_review").Error; err != nil {
		test.Fatal(err)
	}
	chain := check("REQ-001", "修改原有说明")
	if chain.Status != "READY" || len(chain.Groups[0].Changes) != 1 || len(chain.Findings) != 2 ||
		chain.Findings[1].Version != 2 || !strings.Contains(chain.Findings[1].Reason, "REQ-007 → REQ-002 → REQ-001") {
		test.Fatalf("间接引用错误 %+v", chain)
	}
	removed := check("REQ-002", "独立说明")
	unlinked := check("REQ-004", "调整额度说明")
	if unlinked.Status != "READY" || len(unlinked.Findings) != 0 {
		test.Fatal("无引用的对照提案错误")
	}
	if len(removed.Findings) != 2 || !strings.Contains(removed.Findings[1].Reason, "移除引用") {
		test.Fatalf("未提示移除引用 %+v", removed)
	}
	call("POST", other+"/analyses/"+removed.ID+"/groups/G-1/approve", `{"expectedVersion":1}`, 200)
	if log := changesSince(chain.ID); !strings.Contains(log, `"action":"PUBLISH"`) || !strings.Contains(log, `"REQ-002":3`) || !strings.Contains(log, `"incomplete":false`) {
		test.Fatal("发布修订历史错误", log)
	}
	call("POST", other+"/analyses/"+chain.ID+"/groups/G-1/approve", `{"expectedVersion":1}`, 409)
	call("POST", other+"/analyses/"+unlinked.ID+"/groups/G-1/approve", `{"expectedVersion":1}`, 409)
	if err := tx.SavePoint("revalidate").Error; err != nil {
		test.Fatal(err)
	}
	call("POST", other+"/analyses/"+chain.ID+"/revalidate", `{"expectedVersion":1}`, 409)
	recoverURL := other + "/analyses/" + unlinked.ID
	call("POST", recoverURL+"/revalidate", `{"expectedVersion":1}`, 200)
	restored := decodeResult[project.Report](test, call("GET", recoverURL, "", 200))
	if restored.Status != "READY" || restored.Version != 2 || restored.Groups[0].Version != 2 || len(restored.Revalidations) != 1 || restored.Revalidations[0].Checked != 1 || restored.Revalidations[0].By != "bob@example.test" || restored.Revalidations[0].From != unlinked.KnowledgeRevision || restored.Revalidations[0].To != restored.CheckedRevision {
		test.Fatalf("增量核对错误 %+v", restored)
	}
	call("POST", recoverURL+"/revalidate", `{"expectedVersion":1}`, 409)
	call("POST", recoverURL+"/groups/G-1/approve", `{"expectedVersion":1}`, 409)
	call("POST", recoverURL+"/groups/G-1/approve", `{"expectedVersion":2}`, 200)
	if err := tx.RollbackTo("revalidate").Error; err != nil {
		test.Fatal(err)
	}
	recheck := other + "/analyses/" + chain.ID + "/recheck"
	call("POST", recheck, `{"expectedVersion":9}`, 409)
	again := call("POST", recheck, `{"expectedVersion":1}`, 202)
	if string(again) != string(call("POST", recheck, `{"expectedVersion":1}`, 202)) {
		test.Fatal("复核请求重试重复生成报告")
	}
	if processed, err := analysis.ProcessNext(tx); err != nil || !processed {
		test.Fatal("复核分析失败")
	}
	rechecked := decodeResult[project.Report](test, call("GET", other+"/analyses/"+decodeResult[struct{ AnalysisID string }](test, again).AnalysisID, "", 200))
	if rechecked.PreviousReport != chain.ID || rechecked.Status != "READY" || len(rechecked.Findings) != 0 || rechecked.KnowledgeRevision <= chain.KnowledgeRevision {
		test.Fatal("复核报告未清除已失效的路径")
	}
	if rechecked.CheckedSources != 1 || rechecked.ReusedSources != 4 {
		test.Fatalf("应只复核 REQ-002，实际重算 %d，复用 %d", rechecked.CheckedSources, rechecked.ReusedSources)
	}
	private := other + "/interview"
	// 同编号的另一项目以及本项目未发布草稿都不应出现在候选里。
	found := string(call("GET", other+"/search?q=REQ-001", "", 200))
	if !strings.Contains(found, "乙的私有草稿") || strings.Contains(found, "甲的私有草稿") {
		test.Fatal("检索越过项目范围或缺少当前修订")
	}
	if string(call("GET", other+"/search?q=REQ-003", "", 200)) != "[]" {
		test.Fatal("意外检索到草稿")
	}
	planPath := other + "/task-plans"
	previewPath := planPath + "/preview"
	previewBody := `{"code":"REQ-001","sourceVersion":2}`
	call("POST", previewPath, `{"code":"REQ-001","sourceVersion":1}`, 409)
	call("POST", previewPath, `{"code":"REQ-001","sourceVersion":2,"rootId":-1}`, 409)
	beforePreview := decodeResult[project.Project](test, call("GET", other, "", 200))
	suggested := string(call("POST", previewPath, previewBody, 200))
	if !strings.Contains(suggested, "验证边界") || !strings.Contains(suggested, "过期后无法登录") || !strings.Contains(suggested, "实施 · 乙") {
		test.Fatalf("任务拆分依据错误 %s", suggested)
	}
	if len(beforePreview.Tasks) != len(decodeResult[project.Project](test, call("GET", other, "", 200)).Tasks) {
		test.Fatal("生成建议提前创建了任务")
	}
	planBody := `{"code":"REQ-001","sourceVersion":2,"implementation":{"title":"实施"},"checks":[{"title":"检查甲","assignee":"bob@example.test"},{"title":"检查乙"}]}`
	call("POST", planPath, strings.Replace(planBody, "REQ-001", "REQ-003", 1), 409)
	call("POST", planPath, strings.Replace(planBody, "Version\":2", "Version\":1", 1), 409)
	call("POST", planPath, strings.Replace(planBody, `"检查乙"`, `"检查乙","assignee":"unknown@example.test"`, 1), 400)
	beforePlan := decodeResult[project.Project](test, call("GET", other, "", 200))
	for _, t := range beforePlan.Tasks {
		if t.Title == "检查甲" || t.Title == "实施" {
			test.Fatal("规划部分写入")
		}
	}
	call("POST", planPath, planBody, 201)
	call("POST", previewPath, previewBody, 409)
	call("POST", planPath, planBody, 409)
	all := decodeResult[project.Project](test, call("GET", other, "", 200)).Tasks
	if len(all) != len(beforePlan.Tasks)+3 {
		test.Fatal("规划任务数错误")
	}
	root, child, otherChild := all[len(all)-3], all[len(all)-2], all[len(all)-1]
	if !child.Planned || len(child.DependsOn) != 1 || child.DependsOn[0] != root.ID || child.Assignee != "bob@example.test" {
		test.Fatal("依赖或负责人错误")
	}
	patch := func(item project.Task, status string, version int, extra string, want int) {
		call("PATCH", fmt.Sprintf("%s/tasks/%d", other, item.ID), fmt.Sprintf(`{"title":"%s","priority":"中","status":"%s","expectedVersion":%d,"code":"REQ-001"%s}`, item.Title, status, version, extra), want)
	}
	patch(child, "进行中", 1, "", 409)
	patch(root, "待处理", 1, fmt.Sprintf(`,"dependsOn":[%d]`, child.ID), 400)
	patch(child, "待处理", 1, fmt.Sprintf(`,"dependsOn":[%d,%d]`, root.ID, otherChild.ID), 200)
	patch(root, "已完成", 1, "", 200)
	patch(child, "已完成", 2, "", 409)
	patch(otherChild, "已完成", 1, "", 200)
	patch(child, "进行中", 2, "", 200)
	patch(root, "待处理", 2, "", 409)
	const issue = `,"issueUrl":"https://github.com/demo/test/issues/17"`
	patch(root, "已完成", 2, issue, 200)
	patch(child, "进行中", 3, issue, 409)
	patch(child, "进行中", 3, `,"issueUrl":"https://github.com/demo/test/pull/17"`, 400)
	sendIssue := sendDelivery(test, tx, second.Code)
	deliver := func(key, action, state string, sec int) {
		sendIssue(key, "issues", fmt.Sprintf(`{"repository":{"id":42,"full_name":"demo/test"},"action":"%s","issue":{"number":17,"state":"%s","updated_at":"2026-12-29T08:00:%02dZ"}}`, action, state, sec), true, 204)
	}
	deliver("blocked", "reopened", "open", 1)
	var snapshot project.Task
	verifyIssue := func(status, state string, version int) {
		test.Helper()
		if err := tx.Raw("SELECT status,version,issue_state FROM app.tasks WHERE id=?", root.ID).Scan(&snapshot).Error; err != nil || snapshot.Status != status || snapshot.Version != version || snapshot.IssueState != state {
			test.Fatalf("Issue 状态不符 %+v %v", snapshot, err)
		}
	}
	verifyIssue("已完成", "open", 4)
	patch(child, "待处理", 3, "", 200)
	patch(otherChild, "待处理", 2, "", 200)
	deliver("closed", "closed", "closed", 3)
	deliver("closed", "closed", "closed", 3)
	deliver("late", "reopened", "open", 2)
	verifyIssue("已完成", "closed", 5)
	deliver("open", "reopened", "open", 4)
	verifyIssue("待处理", "open", 6)
	patch(root, "进行中", 5, "", 409)
	deliver("done", "closed", "closed", 5)
	verifyIssue("已完成", "closed", 7)
	patch(root, "进行中", 7, "", 200)
	deliver("concurrent", "closed", "closed", 6)
	verifyIssue("进行中", "closed", 9)
	syncPath := fmt.Sprintf("%s/tasks/%d/issue-sync", other, root.ID)
	const reopen = `{"expectedVersion":9,"confirmState":"open"}`
	call("POST", syncPath, reopen, 403)
	test.Setenv("TRACEPLAN_GITHUB_ISSUES_TOKEN", "test-only")
	test.Setenv("TRACEPLAN_GITHUB_PULLS_TOKEN", "test-pull-only")
	fake := &fakeIssues{t: test, state: "closed", sec: 7}
	original := router
	router = routesWithTransport(tx, fake)
	session = alice
	filesURL := other + "/github/pulls/7/files"
	call("GET", filesURL, "", 403)
	call("GET", other+"/github/connection", "", 403)
	if info := string(call("GET", path+"/github/connection", "", 200)); strings.Contains(info, "demo/test") {
		test.Fatal("跨项目泄漏仓库")
	}
	call("POST", syncPath, reopen, 403)
	session = bob
	call("GET", other+"/github/pulls/777/files", "", 404)
	call("GET", filesURL+"?page=2", "", 400)
	call("GET", filesURL+"?page=2&head=old&base=base", "", 409)
	call("GET", filesURL+"?page=2&head=sample-head&base=previous", "", 409)
	if data := string(call("GET", filesURL, "", 200)); !strings.Contains(data, "export_test.go") || !strings.Contains(data, "sample-head") {
		test.Fatal("文件差异不完整")
	}
	if info := string(call("GET", other+"/github/connection", "", 200)); !strings.Contains(info, "demo/test") || !strings.Contains(info, `"issueSync":true`) || strings.Contains(info, "test-only") || strings.Contains(info, "secret") {
		test.Fatal("仓库配置未脱敏或状态错误")
	}
	call("POST", syncPath, reopen, 409)
	call("POST", syncPath, `{"expectedVersion":9,"confirmState":"refresh"}`, 200)
	verifyIssue("进行中", "closed", 10)
	call("POST", syncPath, `{"expectedVersion":10,"confirmState":"open"}`, 200)
	call("POST", syncPath, `{"expectedVersion":10,"confirmState":"open"}`, 409)
	verifyIssue("进行中", "open", 11)
	if fake.writes != 1 {
		test.Fatal("重复写入 GitHub")
	}
	router = original
	patch(root, "已完成", 11, `,"issueUrl":""`, 200)
	deliver("removed", "reopened", "open", 7)
	verifyIssue("已完成", "", 12)
	call("POST", other+"/tasks", `{"code":"REQ-001","expectedSourceVersion":1,"title":"旧版任务","status":"待处理","priority":"中"}`, 409)
	call("POST", other+"/tasks", `{"code":"REQ-001","expectedSourceVersion":2,"title":"新版任务","status":"待处理","priority":"中"}`, 201)
	notes := `{"version":0,"goal":"内部代号","rule":"保密","test":"保密","notes":"私人备注"}`
	call("PUT", private, notes, 200)
	call("PUT", private, notes, 409)
	if !strings.Contains(string(call("GET", private, "", 200)), "私人备注") {
		test.Fatal("无法继续访谈")
	}
	session = alice
	if strings.Contains(string(call("GET", private, "", 200)), "私人备注") {
		test.Fatal("其他成员读到了私人访谈")
	}
	session = bob
	public := `{"version":1,"confirmed":true,"title":"导出","description":"导出表格","criterion":"支持 CSV","decision":"采用通用格式"}`
	call("POST", private+"/publish", strings.Replace(public, "true", "false", 1), 400)
	call("POST", private+"/publish", public, 201)
	call("POST", private+"/publish", public, 409)
	// 已发布的私人会话为空，版本继续递增，旧标签页不能再次创建草稿。
	call("POST", private+"/guide", notes, 400)
	guide := string(call("POST", private+"/guide", `{"goal":"邀请成员","rule":"最多 20 人","test":""}`, 200))
	if !strings.Contains(guide, "21 人") {
		test.Fatal("缺少边界测试建议")
	}
	call("PUT", private, `{"version":2,"goal":"讨论甲","notes":"私人备注","preview":{"title":"改过的标题","decision":"未公开"}}`, 200)
	discussions := private + "/discussions"
	call("POST", discussions, `{"version":3}`, 200)
	call("POST", discussions, `{"version":3}`, 409)
	list := call("GET", discussions, "", 200)
	summaries := decodeResult[[]struct {
		ID   int64
		Goal string
	}](test, list)
	if len(summaries) != 1 || summaries[0].Goal != "讨论甲" || strings.Contains(string(list), "私人备注") {
		test.Fatal("讨论摘要范围错误")
	}
	resume := fmt.Sprintf("%s/%d/resume", discussions, summaries[0].ID)
	session = alice
	if string(call("GET", discussions, "", 200)) != "[]" {
		test.Fatal("跨账号泄露讨论")
	}
	call("PUT", private, `{"version":0,"goal":"另一人"}`, 200)
	call("POST", resume, `{"version":1}`, 404)
	session = bob
	call("PUT", private, `{"version":4,"goal":"讨论乙"}`, 200)
	call("POST", resume, `{"version":4}`, 409)
	resumed := string(call("POST", resume, `{"version":5}`, 200))
	if !strings.Contains(resumed, "改过的标题") || !strings.Contains(resumed, "私人备注") || !strings.Contains(resumed, `"version":6`) {
		test.Fatal("未恢复完整预览和私人备注")
	}
	if !strings.Contains(string(call("GET", discussions, "", 200)), "讨论乙") {
		test.Fatal("切换讨论丢失当前访谈")
	}
	call("POST", resume, `{"version":6}`, 404)
	session = alice
	shared := string(call("GET", private+"/decisions", "", 200)) + string(call("GET", other, "", 200))
	if !strings.Contains(shared, "采用通用格式") || !strings.Contains(shared, "导出表格") || strings.Contains(shared, "私人备注") || strings.Contains(shared, "内部代号") {
		test.Fatal("访谈公开范围错误")
	}
	session = bob
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Remove"}`, 200)
	session = alice
	call("GET", private, "", 404)
	call("GET", discussions, "", 404)
	call("GET", other+"/search?q=REQ-001", "", 404)
	call("GET", private+"/decisions", "", 404)
	call("GET", other+"/acceptance", "", 404)
	call("GET", other+"/analyses/"+report.ID, "", 404)
	session = bob
	addDraft := func(description string) string {
		return decodeResult[project.Card](test, call("POST", other+"/requirements", fmt.Sprintf(`{"title":"批量提交","description":"%s"}`, description), 201)).ID
	}
	up := addDraft("展示导航栏")
	down := addDraft("依赖 [" + up + "] 的导航")
	batchPath := other + "/analyses/batch"
	batchBody := fmt.Sprintf(`{"items":[{"code":"%s","expectedVersion":1},{"code":"%s","expectedVersion":1}]}`, down, up)
	call("POST", batchPath, strings.Replace(batchBody, down, up, 1), 409)
	batch := decodeResult[struct{ Reports []project.Report }](test, call("POST", batchPath, batchBody, 202))
	retry := decodeResult[struct{ Reports []project.Report }](test, call("POST", batchPath, batchBody, 202))
	if len(retry.Reports) != 2 || retry.Reports[0].ID != batch.Reports[0].ID {
		test.Fatal("重试生成重复报告")
	}
	if len(batch.Reports) != 2 || len(batch.Reports[0].Prerequisites) != 1 || batch.Reports[0].Prerequisites[0] != "G-2" {
		test.Fatal("分组依赖错误")
	}
	for range 2 {
		if ok, err := analysis.ProcessNext(tx); err != nil || !ok {
			test.Fatal("批量分析失败", err)
		}
	}
	url1 := other + "/analyses/" + batch.Reports[0].ID
	url2 := other + "/analyses/" + batch.Reports[1].ID
	if body := string(call("POST", url1+"/peers", "{}", 200)); !strings.Contains(body, `"kind":"REFERENCE"`) || !strings.Contains(body, `"groupId":"G-2"`) {
		test.Fatal("组间引用缺失", body)
	}
	const approveBody = `{"expectedVersion":1}`
	if inbox := string(call("GET", "/inbox", "", 200)); !strings.Contains(inbox, `"kind":"DEPENDENCY"`) || !strings.Contains(inbox, "等待 G-2") {
		test.Fatal("未将等待前置组的提案单独标明")
	}
	call("POST", url1+"/groups/G-1/approve", approveBody, 409)
	call("POST", url2+"/groups/G-1/approve", approveBody, 404)
	if err := tx.SavePoint("batch_return").Error; err != nil {
		test.Fatal(err)
	}
	call("POST", url2+"/groups/G-2/reject", `{"expectedVersion":1,"reason":"补充入口"}`, 200)
	call("PATCH", other+"/requirements/"+up, `{"expectedVersion":1,"description":"依赖 [`+down+`]"}`, 200)
	call("POST", url2+"/recheck", `{"expectedVersion":2,"expectedBaseVersion":2,"useCurrentDraft":true}`, 409)
	call("PATCH", other+"/requirements/"+up, `{"expectedVersion":2,"description":"补充导航入口"}`, 200)
	resend := `{"expectedVersion":2,"expectedBaseVersion":3,"useCurrentDraft":true}`
	resubmitted := decodeResult[struct{ AnalysisID string }](test, call("POST", url2+"/recheck", resend, 202))
	replacement := decodeResult[project.Report](test, call("GET", other+"/analyses/"+resubmitted.AnalysisID, "", 200))
	if replacement.GroupID != "G-2" || replacement.BatchID != batch.Reports[0].ID || replacement.Proposal != "补充导航入口" {
		test.Fatal("退回后未采用最新草稿")
	}
	if err := tx.RollbackTo("batch_return").Error; err != nil {
		test.Fatal(err)
	}
	r2 := call("POST", url2+"/groups/G-2/approve", approveBody, 200)
	type receiptGroup struct{ GroupID, ReceiptID, Status string }
	got := decodeResult[receiptGroup](test, r2)
	if got.GroupID != "G-2" || got.Status != "APPLIED" || got != decodeResult[receiptGroup](test, call("POST", url2+"/groups/G-2/approve", approveBody, 200)) {
		test.Fatal("分组回执错误")
	}
	call("POST", url1+"/groups/G-1/approve", approveBody, 409)
	newID := decodeResult[struct{ AnalysisID string }](test, call("POST", url1+"/recheck", approveBody, 202)).AnalysisID
	if ok, err := analysis.ProcessNext(tx); err != nil || !ok {
		test.Fatal("下游复核失败", err)
	}
	call("POST", other+"/analyses/"+newID+"/groups/G-1/approve", approveBody, 200)
	mixedDraft := addDraft("导航配置引用 [" + up + "]")
	if body := string(call("POST", batchPath, strings.Replace(batchBody, down, mixedDraft, 1), 409)); !strings.Contains(body, "KEY_REUSED") {
		test.Fatal("请求编号冲突未拦截")
	}
	batchKey = "batch-2"
	mixed := fmt.Sprintf(`{"items":[{"code":"%s","expectedVersion":2,"proposedDescription":"导航栏增加用户菜单"},{"code":"%s","expectedVersion":1}]}`, up, mixedDraft)
	call("POST", batchPath, strings.Replace(mixed, "导航栏增加用户菜单", "展示导航栏", 1), 409)
	call("POST", batchPath, strings.Replace(mixed, "导航栏增加用户菜单", "["+mixedDraft+"]", 1), 409)
	mixedReports := decodeResult[struct{ Reports []project.Report }](test, call("POST", batchPath, mixed, 202)).Reports
	if len(mixedReports) != 2 || len(mixedReports[1].Prerequisites) != 1 || mixedReports[1].Prerequisites[0] != "G-1" {
		test.Fatal("混合送审依赖错误")
	}
	for range 2 {
		if ok, err := analysis.ProcessNext(tx); err != nil || !ok {
			test.Fatal("混合分析失败", err)
		}
	}
	call("POST", other+"/analyses/"+mixedReports[1].ID+"/groups/G-2/approve", approveBody, 409)
	call("POST", other+"/analyses/"+mixedReports[0].ID+"/groups/G-1/approve", approveBody, 200)
	if ok, err := analysis.ProcessNext(tx); err != nil || !ok {
		test.Fatal("混合自动复核失败", err)
	}
	recheckedID := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/analyses/"+mixedReports[1].ID+"/recheck", approveBody, 202)).AnalysisID
	afterMixed := decodeResult[project.Report](test, call("GET", other+"/analyses/"+recheckedID, "", 200))
	if afterMixed.TriggeredBy != mixedReports[0].ID || afterMixed.Groups[0].ID != "G-2" || !strings.Contains(fmt.Sprint(afterMixed.Findings), "导航栏增加用户菜单") {
		test.Fatal("下游未读到新发布的正文")
	}
	pausedID := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/"+mixedDraft+"/analyses", fmt.Sprintf(`{"expectedVersion":1,"proposedDescription":"导航配置引用 [%s]"}`, up), 202)).AnalysisID
	if err := tx.Exec(`UPDATE app.analyses SET report=report||'{"attempts":2,"retryAt":"2099-01-01T00:00:00Z"}'::jsonb WHERE 'A-'||id=?`, pausedID).Error; err != nil {
		test.Fatal(err)
	}
	if ok, err := analysis.ProcessNext(tx); err != nil || ok {
		test.Fatal("提前重试", err)
	}
	if err := tx.Exec(`UPDATE app.analyses SET report=(report-'retryAt')||'{"attempts":3,"status":"RUNNING"}'::jsonb,claimed_at=now()-interval '1 minute' WHERE 'A-'||id=?`, pausedID).Error; err != nil {
		test.Fatal(err)
	}
	if ok, err := analysis.ProcessNext(tx); err != nil || !ok {
		test.Fatal("未处理失去心跳的任务", err)
	}
	pausedURL := other + "/analyses/" + pausedID
	if item := decodeResult[project.Report](test, call("GET", pausedURL, "", 200)); item.Status != "PAUSED" || item.Attempts != 3 {
		test.Fatal("超限没有暂停")
	}
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), `"kind":"PAUSED"`) {
		test.Fatal("暂停任务没有待办")
	}
	restarted := call("POST", pausedURL+"/recheck", approveBody, 202)
	if strings.Contains(string(call("GET", "/inbox", "", 200)), `"kind":"PAUSED"`) {
		test.Fatal("已恢复的任务仍有待办")
	}
	if string(restarted) != string(call("POST", pausedURL+"/recheck", approveBody, 202)) {
		test.Fatal("重复恢复")
	}
	if ok, err := analysis.ProcessNext(tx); err != nil || !ok {
		test.Fatal("无法恢复", err)
	}
	paidID := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/"+mixedDraft+"/analyses", fmt.Sprintf(`{"expectedVersion":1,"proposedDescription":"导航配置引用 [%s]"}`, up), 202)).AnalysisID
	invocations := 0
	model := &analysis.ProjectModel{ProjectID: projectUUID, Provider: "openai", Model: "test-only", CeilingMicros: 5000000, Invoke: func(context.Context, string, string, map[string]string, bool) ([]project.Finding, *workspace.Charge, error) {
		invocations++
		return []project.Finding{}, &workspace.Charge{Outcome: "OK", CostMicros: 100, DurationMS: 1}, nil
	}}
	if ok, err := analysis.ProcessNextWithModel(tx, model); !ok || err != nil || invocations != 0 {
		test.Fatal("预算不足时不应调用", err)
	}
	paidURL := other + "/analyses/" + paidID
	paused := decodeResult[project.Report](test, call("GET", paidURL, "", 200))
	if paused.Status != "PAUSED" || paused.PauseReason != "BUDGET" || paused.Proposal != "导航配置引用 ["+up+"]" {
		test.Fatalf("预算暂停错误 %+v", paused)
	}
	call("PUT", budgetURL, fmt.Sprintf(`{"month":"%s","limitCents":1000,"warnPercent":80,"expectedVersion":3}`, currentMonth), 200)
	nextPaid := decodeResult[struct{ AnalysisID string }](test, call("POST", paidURL+"/recheck", approveBody, 202)).AnalysisID
	if ok, err := analysis.ProcessNextWithModel(tx, model); !ok || err != nil || invocations != 1 {
		test.Fatal("调整预算后未恢复", err)
	}
	if item := decodeResult[project.Report](test, call("GET", other+"/analyses/"+nextPaid, "", 200)); item.Status != "READY" || item.PreviousReport != paidID || item.Proposal != paused.Proposal {
		test.Fatal("恢复后提案错误", item)
	}
	uncertainID := decodeResult[struct{ AnalysisID string }](test, call("POST", other+"/requirements/"+mixedDraft+"/analyses", fmt.Sprintf(`{"expectedVersion":1,"proposedDescription":"导航配置引用 [%s]"}`, up), 202)).AnalysisID
	model.Invoke = func(context.Context, string, string, map[string]string, bool) ([]project.Finding, *workspace.Charge, error) {
		return nil, nil, context.DeadlineExceeded
	}
	if ok, err := analysis.ProcessNextWithModel(tx, model); !ok || err != nil {
		test.Fatal(err)
	}
	uncertainURL := other + "/analyses/" + uncertainID
	if data := string(call("POST", uncertainURL+"/recheck", approveBody, 409)); !strings.Contains(data, "BILLING_PENDING") {
		test.Fatal(data)
	}
	if err := workspace.Settle(billing, "analyze/"+uncertainID, &workspace.Charge{Outcome: "TIMEOUT", DurationMS: 123, CostMicros: 10}); err != nil {
		test.Fatal(err)
	}
	call("POST", uncertainURL+"/recheck", approveBody, 202)
	filteredCalls := usageURL + "/calls?month=" + currentMonth + "&report=" + uncertainID
	call("GET", filteredCalls+"&task=invalid", "", 400)
	call("GET", filteredCalls+"&outcome=OK&failed=true", "", 400)
	if data := string(call("GET", filteredCalls+"&task=search", "", 200)); !strings.Contains(data, `"items":[]`) {
		test.Fatal(data)
	}
	if calls := string(call("GET", filteredCalls+"&task=analyze&outcome=TIMEOUT", "", 200)); !strings.Contains(calls, `"attempt":1`) || !strings.Contains(calls, `"outcome":"TIMEOUT"`) {
		test.Fatal(calls)
	}
	if ok, err := analysis.ProcessNext(tx); !ok || err != nil {
		test.Fatal(err)
	}
	retirePath := other + "/requirements/" + up
	call("POST", other+"/requirements/"+mixedDraft+"/analyses", `{"expectedVersion":1,"retireReason":"错误操作"}`, 400)
	retireID := decodeResult[struct{ AnalysisID string }](test, call("POST", retirePath+"/analyses", `{"expectedVersion":3,"retireReason":"旧版导航已下线"}`, 202)).AnalysisID
	if ok, err := analysis.ProcessNext(tx); !ok || err != nil {
		test.Fatal(err)
	}
	beforeRetire := decodeResult[project.Project](test, call("GET", other, "", 200))
	if !strings.Contains(string(call("GET", retirePath, "", 200)), "CONFIRMED") {
		test.Fatal("审批前已废弃")
	}
	reviewPath := other + "/analyses/" + retireID + "/groups/G-1"
	call("PUT", reviewPath+"/reviewer", `{"expectedVersion":1,"email":"unknown@example.test"}`, 409)
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Member"}`, 200)
	call("PUT", reviewPath+"/reviewer", `{"expectedVersion":1,"email":"alice@example.test"}`, 409)
	session = alice
	call("PUT", reviewPath+"/reviewer", `{"expectedVersion":1,"email":"bob@example.test"}`, 403)
	session = bob
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Admin"}`, 200)
	call("PUT", reviewPath+"/reviewer", `{"expectedVersion":1,"email":"alice@example.test"}`, 200)
	if strings.Contains(string(call("GET", "/inbox", "", 200)), `"id":"`+retireID+`"`) {
		test.Fatal("待办仍在转交人列表中")
	}
	session = alice
	call("PUT", reviewPath+"/reviewer", `{"expectedVersion":1,"email":""}`, 409)
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), "已指派给我") {
		test.Fatal("未收到转交待办")
	}
	session = bob
	call("POST", other+"/members", `{"email":"alice@example.test","role":"Member"}`, 200)
	if !strings.Contains(string(call("GET", "/inbox", "", 200)), `"id":"`+retireID+`"`) {
		test.Fatal("撤权未恢复共同处理")
	}
	restoredReview := decodeResult[project.Report](test, call("GET", other+"/analyses/"+retireID, "", 200))
	if restoredReview.Reviewer != "" || restoredReview.Groups[0].Version != 3 || len(restoredReview.Assignments) != 2 {
		test.Fatal("转交记录不完整")
	}
	call("POST", reviewPath+"/approve", approveBody, 409)
	call("POST", reviewPath+"/approve", `{"expectedVersion":3}`, 200)
	call("PUT", reviewPath+"/reviewer", `{"expectedVersion":2,"email":""}`, 409)
	afterRetire := decodeResult[project.Project](test, call("GET", other, "", 200))
	var indexCleared bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM app.index_input WHERE project_id=? AND code=? AND version=4 AND current_version IS NULL AND description IS NULL)`, projectUUID, up).Scan(&indexCleared).Error; err != nil || !indexCleared {
		test.Fatal("未发出废弃索引清理事件", err)
	}
	if item := decodeResult[project.Report](test, call("GET", other+"/analyses/"+nextPaid, "", 200)); item.Status != "STALE" {
		test.Fatal("废弃后旧报告仍可审批")
	}
	if len(beforeRetire.Tasks) != len(afterRetire.Tasks) || !strings.Contains(string(call("GET", retirePath, "", 200)), "DEPRECATED") {
		test.Fatal("废弃状态或任务错误")
	}
	if !strings.Contains(string(call("GET", retirePath+"?version=3", "", 200)), "CONFIRMED") {
		test.Fatal("废弃丢失历史版本")
	}
	call("POST", retirePath+"/analyses", `{"expectedVersion":4,"proposedDescription":"重新启用"}`, 409)
	if data := string(call("GET", other+"/search?q="+up, "", 200)); strings.Contains(data, "导航栏增加用户菜单") {
		test.Fatal("废弃需求仍作为当前依据", data)
	}
	team := decodeResult[workspace.Team](test, call("POST", "/workspaces", `{"name":"测试空间"}`, 201))
	membersURL := "/workspaces/" + team.Code + "/members"
	policyURL := "/workspaces/" + team.Code + "/model-policy"
	policyBody := `{"providers":["openai"],"personalKeys":true,"expectedVersion":1}`
	teamProject := fmt.Sprintf(`{"name":"空间内私有项目","workspace":"%s"}`, team.Code)
	session = alice
	call("GET", membersURL, "", 404)
	call("GET", policyURL, "", 404)
	call("PUT", policyURL, policyBody, 409)
	call("POST", "/projects", teamProject, 409)
	session = bob
	call("POST", membersURL, `{"email":"alice@example.test","role":"Admin","expectedVersion":1}`, 200)
	call("POST", membersURL, `{"email":"alice@example.test","role":"Member","expectedVersion":1}`, 409)
	session = alice
	call("POST", membersURL, `{"email":"bob@example.test","role":"Member","expectedVersion":2}`, 403)
	privateTeam := decodeResult[project.Summary](test, call("POST", "/projects", teamProject, 201))
	if privateTeam.Workspace != team.Code {
		test.Fatal("创建到了错误空间")
	}
	session = bob
	call("GET", "/projects/"+privateTeam.Code, "", 404)
	if strings.Contains(string(call("GET", "/projects", "", 200)), "空间内私有项目") {
		test.Fatal("空间负责人看到私有项目")
	}
	session = alice
	internal := decodeResult[project.Summary](test, call("POST", "/projects", strings.Replace(teamProject, `{"name"`, `{"internal":true,"name"`, 1), 201))
	internalURL := "/projects/" + internal.Code
	call("PUT", internalURL+"/model-usage/budget", fmt.Sprintf(`{"month":"%s","limitCents":200,"warnPercent":80,"expectedVersion":0}`, currentMonth), 200)
	var internalID string
	if err := tx.Raw("SELECT id FROM app.projects WHERE 'P-'||number=?", internal.Code).Scan(&internalID).Error; err != nil {
		test.Fatal(err)
	}
	teamBilling := tx.WithContext(project.WithID(context.Background(), internalID))
	probe := workspace.Reservation{RequestID: "policy-check", Provider: "openai", Model: "test-only", Payer: "PROJECT", Task: "analyze", CeilingMicros: 200}
	if _, err := workspace.Reserve(teamBilling, probe); err != workspace.ErrPolicy {
		test.Fatal(err)
	}
	call("PUT", policyURL, strings.Replace(policyBody, "openai", "unknown", 1), 400)
	call("PUT", policyURL, policyBody, 200)
	call("PUT", policyURL, policyBody, 409)
	if data := string(call("GET", policyURL, "", 200)); !strings.Contains(data, `"providers":["openai"]`) {
		test.Fatal(data)
	}
	probe.Payer = "PERSONAL"
	grantsURL := "/workspaces/" + team.Code + "/key-grants"
	type keyGrant struct {
		KeyVersion, Revision int64
		Active               bool
	}
	readGrant := func() keyGrant {
		rows := decodeResult[[]keyGrant](test, call("GET", grantsURL, "", 200))
		if len(rows) != 1 {
			test.Fatal("个人授权列表错误")
		}
		return rows[0]
	}
	setGrant := func(item keyGrant, active bool, status int) {
		call("PUT", grantsURL, fmt.Sprintf(`{"provider":"openai","policyVersion":2,"keyVersion":%d,"revision":%d,"active":%t}`, item.KeyVersion, item.Revision, active), status)
	}
	initialGrant := readGrant()
	setGrant(initialGrant, true, 200)
	setGrant(initialGrant, true, 409)
	grantedKey := readGrant()
	var aliceID string
	if err := tx.Raw("SELECT id FROM app.users WHERE email='alice@example.test'").Scan(&aliceID).Error; err != nil {
		test.Fatal(err)
	}
	checkKey := func(revision int64, want bool) {
		used := false
		err := workspace.WithPersonalKey(teamBilling, aliceID, "openai", revision, func(secret []byte) error {
			used = string(secret) == "fake-test-key-5678"
			return nil
		})
		if used != want || (want && err != nil) || (!want && err != workspace.ErrPolicy) {
			test.Fatal("密钥授权检查失败", err)
		}
	}
	checkKey(grantedKey.Revision, true)
	if !grantedKey.Active {
		test.Fatal("授权未生效")
	}
	session = bob
	if string(call("GET", grantsURL, "", 200)) != "[]" {
		test.Fatal("他人可见个人密钥授权")
	}
	session = alice
	setGrant(grantedKey, false, 200)
	checkKey(grantedKey.Revision, false)
	if readGrant().Active {
		test.Fatal("撤销未生效")
	}
	setGrant(readGrant(), true, 200)
	call("PUT", "/model-keys", fmt.Sprintf(`{"provider":"openai","secret":"test-fake-key-9090","expectedVersion":%d}`, initialGrant.KeyVersion), 200)
	if readGrant().Active {
		test.Fatal("替换后仍在沿用旧授权")
	}
	setGrant(readGrant(), true, 200)
	if _, err := workspace.Reserve(teamBilling, probe); err != workspace.ErrPolicy {
		test.Fatal(err)
	}
	probe.Payer = "PROJECT"
	if created, err := workspace.Reserve(teamBilling, probe); !created || err != nil {
		test.Fatal(err)
	}
	call("PUT", policyURL, `{"providers":[],"personalKeys":false,"expectedVersion":2}`, 200)
	if string(call("GET", grantsURL, "", 200)) != "[]" {
		test.Fatal("策略收回后仍可使用个人密钥")
	}
	if data := string(call("GET", internalURL+"/model-usage?month="+currentMonth, "", 200)); !strings.Contains(data, `"policyVersion":2`) {
		test.Fatal(data)
	}
	if err := workspace.Settle(teamBilling, probe.RequestID, &workspace.Charge{CostMicros: 100, DurationMS: 1, Outcome: "OK"}); err != nil {
		test.Fatal(err)
	}
	if data := string(call("GET", internalURL+"/model-usage/calls?month="+currentMonth, "", 200)); !strings.Contains(data, `"policyVersion":2`) || !strings.Contains(data, `"provider":"openai"`) {
		test.Fatal(data)
	}
	probe.RequestID = "blocked"
	if _, err := workspace.Reserve(teamBilling, probe); err != workspace.ErrPolicy {
		test.Fatal(err)
	}
	call("POST", internalURL+"/documents", `{"title":"团队手册","body":"公开内容","visibility":"PROJECT"}`, 201)
	call("POST", internalURL+"/documents", `{"title":"私人手册","body":"不能泄漏","visibility":"PRIVATE"}`, 201)
	session = bob
	sharedProject := decodeResult[project.Project](test, call("GET", internalURL, "", 200))
	if !sharedProject.Inherited || sharedProject.Role != "Viewer" || len(sharedProject.Documents) != 1 || sharedProject.Documents[0].Title != "团队手册" {
		test.Fatal("内部可见范围错误")
	}
	call("POST", internalURL+"/requirements", `{"title":"越权","description":"越权"}`, 403)
	call("GET", internalURL+"/members", "", 403)
	call("PUT", internalURL+"/visibility", `{"expectedVersion":1,"internal":false}`, 403)
	call("GET", internalURL+"/visibility/history", "", 403)
	session = alice
	call("PUT", internalURL+"/visibility", `{"expectedVersion":1,"internal":false}`, 200)
	session = bob
	call("GET", internalURL, "", 404)
	session = alice
	call("PUT", internalURL+"/visibility", `{"expectedVersion":1,"internal":true}`, 409)
	call("PUT", internalURL+"/visibility", `{"expectedVersion":2,"internal":true}`, 200)
	scopeHistory := decodeResult[struct {
		Items []struct {
			Version  int
			Internal bool
			Actor    string
		}
	}](test, call("GET", internalURL+"/visibility/history", "", 200))
	if len(scopeHistory.Items) != 2 || scopeHistory.Items[0].Version != 3 || !scopeHistory.Items[0].Internal || scopeHistory.Items[1].Internal || scopeHistory.Items[0].Actor == "" {
		test.Fatalf("unexpected visibility history: %+v", scopeHistory)
	}
	session = bob
	call("GET", internalURL, "", 200)
	session = alice
	call("POST", internalURL+"/members", `{"email":"bob@example.test","role":"Member"}`, 200)
	scopedDoc := decodeResult[struct{ ID int64 }](test, call("POST", internalURL+"/documents", `{"title":"限定资料","body":"私人正文","visibility":"SELECTED","readers":["bob@example.test"]}`, 201))
	scopedURL := fmt.Sprintf("%s/documents/%d", internalURL, scopedDoc.ID)
	call("POST", scopedURL+"/comments", annotation, 201)
	call("PATCH", scopedURL, `{"expectedVersion":1,"title":"公开资料","body":"当前可见","visibility":"PROJECT"}`, 200)
	session = bob
	call("PUT", internalURL+"/interview", `{"version":0,"goal":"团队内个人草稿"}`, 200)
	call("POST", internalURL+"/interview/discussions", `{"version":1}`, 200)
	call("PUT", internalURL+"/interview", `{"version":2,"goal":"个人补充"}`, 200)
	ref := fmt.Sprintf(`{"question":"历史私人问题","audience":"personal","sources":[{"code":"DOC-%d","version":1}]}`, sharedProject.Documents[0].ID)
	call("POST", internalURL+"/conversations", ref, 201)
	session = alice
	call("POST", internalURL+"/members", `{"email":"bob@example.test","role":"Viewer"}`, 200)
	session = bob
	if item := decodeResult[project.Project](test, call("GET", internalURL, "", 200)); item.Inherited || item.Role != "Viewer" {
		test.Fatal("显式查看者标识错误")
	}
	if !strings.Contains(string(call("GET", scopedURL+"/comments?version=1", "", 200)), "私人批注") {
		test.Fatal("缺少原指定读者的批注")
	}
	if data := string(call("GET", scopedURL+"/export?version=1", "", 200)); !strings.Contains(data, "私人正文") || strings.Contains(data, "私人批注") {
		test.Fatal("历史导出内容错误")
	}
	session = alice
	call("POST", internalURL+"/members", `{"email":"bob@example.test","role":"Remove"}`, 200)
	session = bob
	if item := decodeResult[project.Project](test, call("GET", internalURL, "", 200)); !item.Inherited || item.Role != "Viewer" {
		test.Fatal("继承查看者标识错误")
	}
	if history := string(call("GET", scopedURL+"/versions", "", 200)); strings.Contains(history, "私人正文") || !strings.Contains(history, "当前可见") {
		test.Fatal("继承查看者读到了受限版本")
	}
	if string(call("GET", scopedURL+"/comments?version=1", "", 200)) != "[]" {
		test.Fatal("继承查看者读到了受限批注")
	}
	call("GET", scopedURL+"/export?version=1", "", 404)
	call("GET", scopedURL+"/export?version=1&version=2", "", 400)
	call("GET", scopedURL+"/export?version=2", "", 200)
	if strings.Contains(string(call("GET", internalURL+"/interview", "", 200)), "个人补充") || string(call("GET", internalURL+"/interview/discussions", "", 200)) != "[]" || string(call("GET", internalURL+"/conversations?audience=personal", "", 200)) != "[]" {
		test.Fatal("继承只读访问暴露了原项目成员的私人记录")
	}
	teamOfBob := decodeResult[project.Summary](test, call("POST", "/projects", fmt.Sprintf(`{"workspace":"%s","internal":true,"name":"共享项目"}`, team.Code), 201))
	transferURL := "/projects/" + privateTeam.Code
	session = alice
	call("PUT", transferURL+"/owner", `{"email":"bob@example.test","expectedVersion":1}`, 409)
	call("POST", transferURL+"/members", `{"email":"bob@example.test","role":"Member","expectedVersion":1}`, 200)
	call("PUT", transferURL+"/owner", `{"email":"bob@example.test","expectedVersion":1}`, 409)
	call("PUT", transferURL+"/owner", `{"email":"bob@example.test","expectedVersion":2}`, 200)
	call("GET", transferURL+"/members", "", 403)
	call("PUT", transferURL+"/owner", `{"email":"bob@example.test","expectedVersion":4}`, 403)
	session = bob
	if events := string(call("GET", transferURL+"/members/history", "", 200)); !strings.Contains(events, `"newRole":"Owner"`) || !strings.Contains(events, `"newRole":"Admin"`) {
		test.Fatal("转交记录不完整")
	}
	session = alice
	call("GET", "/projects/"+teamOfBob.Code, "", 200)
	session = bob
	unmanagedURL := "/workspaces/" + team.Code + "/unmanaged"
	orphan := decodeResult[project.Summary](test, call("POST", "/projects", teamProject, 201))
	recoverBody := fmt.Sprintf(`{"code":"%s","email":"alice@example.test","expectedVersion":1}`, orphan.Code)
	call("PUT", unmanagedURL, recoverBody, 409)
	// 在回滚事务中模拟历史项目只剩管理员及管理角色全部缺失。
	for _, role := range []string{"Admin", "Member"} {
		if err := tx.Exec(`UPDATE app.project_members SET role=? WHERE project_id=(SELECT id FROM app.projects WHERE 'P-'||number=?)`, role, orphan.Code).Error; err != nil {
			test.Fatal(err)
		}
		if role == "Admin" {
			call("PUT", unmanagedURL, recoverBody, 409)
		}
	}
	if data := string(call("GET", unmanagedURL, "", 200)); !strings.Contains(data, orphan.Code) || strings.Contains(data, "私有项目") {
		test.Fatal(data)
	}
	session = alice
	call("PUT", unmanagedURL, recoverBody, 404)
	session = bob
	call("PUT", unmanagedURL, recoverBody, 200)
	call("PUT", unmanagedURL, recoverBody, 409)
	session = alice
	if events := string(call("GET", "/projects/"+orphan.Code+"/members/history", "", 200)); !strings.Contains(events, `"actor":"bob@example.test"`) {
		test.Fatal(events)
	}
	session = bob
	call("POST", membersURL, `{"email":"alice@example.test","role":"Remove","expectedVersion":2}`, 200)
	call("PUT", transferURL+"/owner", `{"email":"alice@example.test","expectedVersion":4}`, 409)
	session = alice
	call("GET", "/projects/"+teamOfBob.Code, "", 404)
	call("GET", internalURL, "", 200)
}
