package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"traceplan/api/internal/platform/database"
)

type fakeLogin struct {
	t        *testing.T
	id       int
	verified bool
	scope    string
	email    string
}

func (f *fakeLogin) RoundTrip(req *http.Request) (*http.Response, error) {
	var data string
	switch req.URL.String() {
	case "https://github.com/login/oauth/access_token":
		if req.FormValue("code") != "sample" || len(req.FormValue("code_verifier")) != 43 {
			f.t.Fatal("缺少 PKCE 校验")
		}
		data = fmt.Sprintf(`{"access_token":"local-only","scope":%q}`, f.scope)
	case "https://api.github.com/user":
		if req.Header.Get("Authorization") != "Bearer local-only" {
			f.t.Fatal("未携带登录凭据")
		}
		data = fmt.Sprintf(`{"id":%d}`, f.id)
	case "https://api.github.com/user/emails":
		data = fmt.Sprintf(`[{"primary":true,"verified":%t,"email":%q}]`, f.verified, f.email)
	default:
		f.t.Fatal("登录越过用户信息范围")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{}}, nil
}

func TestGitHubLogin(t *testing.T) {
	dsn := os.Getenv("TRACEPLAN_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("需要本地数据库")
	}
	db, err := database.NewPostgres(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	t.Setenv("TRACEPLAN_GITHUB_LOGIN_ID", "local")
	t.Setenv("TRACEPLAN_GITHUB_LOGIN_SECRET", "fake")
	t.Setenv("TRACEPLAN_GITHUB_LOGIN_CALLBACK", "http://localhost:3000/api/v1/auth/github/callback")
	fake := &fakeLogin{t, 781, true, "user:email", "oauth@example.test"}
	router := routesWithTransport(tx, fake)
	call := func(method, path, body string, cookie *http.Cookie, want int) *http.Response {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/auth/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		return w.Result()
	}
	credentials := `{"email":"oauth@example.test","password":"local-pass"}`
	call("POST", "register", credentials, nil, 200)
	flow := func(want string) *http.Cookie {
		t.Helper()
		start := call("GET", "github/start", "", nil, 302)
		loc, err := start.Location()
		if err != nil || loc.Query().Get("scope") != "user:email" || loc.Query().Get("code_challenge_method") != "S256" {
			t.Fatal("授权参数错误")
		}
		verifier := start.Cookies()[0]
		callback := "github/callback?code=sample&state=" + loc.Query().Get("state")
		if call("GET", callback, "", nil, 303).Header.Get("Location") != "/login?github=failed" {
			t.Fatal("缺少浏览器绑定")
		}
		res := call("GET", callback, "", verifier, 303)
		if res.Header.Get("Location") != want {
			t.Fatal(res.Header.Get("Location"))
		}
		if call("GET", callback, "", verifier, 303).Header.Get("Location") != "/login?github=failed" {
			t.Fatal("授权码重复使用")
		}
		for _, c := range res.Cookies() {
			if c.Value != "" {
				return c
			}
		}
		return nil
	}
	pending := flow("/login?github=bind")
	call("POST", "github/bind", strings.Replace(credentials, "local-pass", "wrong-pass", 1), pending, 401)
	call("POST", "github/bind", credentials, pending, 200)
	call("POST", "github/bind", credentials, pending, 401)
	if flow("/projects").Name != "traceplan_session" {
		t.Fatal("未创建会话")
	}
	fake.id++
	fake.verified = false
	flow("/projects")
	fake.verified = true
	flow("/projects")
	var pendingEmail bool
	if err := tx.Raw("SELECT needs_email FROM app.github_identities WHERE github_id=?", fake.id).Scan(&pendingEmail).Error; err != nil || !pendingEmail {
		t.Fatal("已有邮箱不应合并账号", err)
	}
	fake.email = "later@example.test"
	flow("/projects")
	var storedEmail string
	if err := tx.Raw("SELECT u.email FROM app.github_identities g JOIN app.users u ON g.user_id=u.id WHERE g.github_id=? AND NOT g.needs_email", fake.id).Scan(&storedEmail).Error; err != nil || storedEmail != fake.email {
		t.Fatal("补充邮箱失败", err)
	}
	fake.scope = "repo,user:email"
	flow("/login?github=failed")
}
