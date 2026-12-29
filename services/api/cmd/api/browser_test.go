package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"testing"
	"traceplan/api/internal/analysis"
	"traceplan/api/internal/platform/database"
	"traceplan/api/internal/project"
)

// 用独立的 HTTP 测试服务运行真实路由，所有接口共用一个可回滚事务，避免污染演示数据。
func TestBrowser(t *testing.T) {
	temporaryKey(t)
	dsn := os.Getenv("TRACEPLAN_TEST_DATABASE_URL")
	if dsn == "" || os.Getenv("TRACEPLAN_BROWSER_TEST") != "1" {
		t.Skip("需要本地演示库、Web、AI 和 Playwright")
	}
	db, err := database.NewPostgres(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	t.Setenv("TRACEPLAN_GITHUB_LOGIN_ID", "local")
	t.Setenv("TRACEPLAN_GITHUB_LOGIN_SECRET", "fake")
	t.Setenv("TRACEPLAN_GITHUB_LOGIN_CALLBACK", "http://127.0.0.1:3000/api/v1/auth/github/callback")
	router := routesWithTransport(tx, &fakeLogin{t, 782, true, "user:email", "browser@example.test"})
	// 浏览器会并行加载多个接口，测试事务只有一条数据库连接。
	var txMu sync.Mutex
	// 仅测试服务器提供此入口，向同一回滚事务的 GitHub 路由投递本地签名样本。
	sample := regexp.MustCompile(`^/test/merge/(P-[0-9]+)$`)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		txMu.Lock()
		defer txMu.Unlock()
		if match := sample.FindStringSubmatch(request.URL.Path); match != nil && request.Method == "POST" {
			checkDelivery(t, tx, match[1], 17)(39, "utf8-export", "c", "success")
			mergeDelivery(t, tx, match[1])("browser-merge", 42, 17, true, 204)
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		router.ServeHTTP(writer, request)
		// 演示库已有负责人时，只给本次注册的测试账号临时授予管理员权限。
		if request.URL.Path == "/api/v1/auth/register" && request.Method == "POST" {
			if err := tx.Exec(`INSERT INTO app.project_members(project_id,user_id,role) SELECT ?,id,'Admin' FROM app.users WHERE email='browser@example.test' ON CONFLICT DO NOTHING`, project.ID).Error; err != nil {
				t.Error(err)
			}
		}
		if request.Method == "POST" {
			for {
				done, err := analysis.ProcessNext(tx)
				if err != nil {
					t.Error(err)
					break
				}
				if !done {
					break
				}
			}
		}
	}))
	defer server.Close()
	command := exec.Command("node", "../../../../scripts/browser-test.cjs", server.URL)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, output)
	}
	t.Log(string(output))
}
