package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"
)

type githubLogin struct {
	id, secret, callback string
	client               *http.Client
}

func loginConfig(transport http.RoundTripper) githubLogin {
	return githubLogin{os.Getenv("TRACEPLAN_GITHUB_LOGIN_ID"), os.Getenv("TRACEPLAN_GITHUB_LOGIN_SECRET"), os.Getenv("TRACEPLAN_GITHUB_LOGIN_CALLBACK"),
		&http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (g githubLogin) enabled() bool {
	u, err := url.Parse(g.callback)
	return g.id != "" && g.secret != "" && err == nil && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.Path == "/api/v1/auth/github/callback" &&
		(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))
}

func (g githubLogin) authorize(state, verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return "https://github.com/login/oauth/authorize?" + url.Values{
		"client_id": {g.id}, "redirect_uri": {g.callback}, "scope": {"user:email"}, "state": {state},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}.Encode()
}

func verifierToken() string {
	data := make([]byte, 32)
	rand.Read(data)
	return base64.RawURLEncoding.EncodeToString(data)
}

func (g githubLogin) read(req *http.Request, out any) error {
	req.Header.Set("Accept", "application/json")
	res, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return ErrLogin
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// 登录凭据只用于读取稳定账号编号和已验证主邮箱。禁止转交仓库客户端。
func (g githubLogin) identity(ctx context.Context, code, verifier string) (int64, string, error) {
	form := url.Values{"client_id": {g.id}, "client_secret": {g.secret}, "code": {code}, "redirect_uri": {g.callback}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var grant struct {
		Token string `json:"access_token"`
		Scope string `json:"scope"`
	}
	if g.read(req, &grant) != nil || grant.Token == "" || grant.Scope != "user:email" {
		return 0, "", ErrLogin
	}
	get := func(path string, out any) error {
		req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/user"+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+grant.Token)
		return g.read(req, out)
	}
	var user struct{ ID int64 }
	if get("", &user) != nil || user.ID <= 0 {
		return 0, "", ErrLogin
	}
	var emails []struct {
		Email             string
		Primary, Verified bool
	}
	if get("/emails", &emails) != nil {
		return 0, "", ErrLogin
	}
	for _, item := range emails {
		if item.Primary && item.Verified {
			email := strings.ToLower(strings.TrimSpace(item.Email))
			addr, err := mail.ParseAddress(email)
			if err != nil || addr.Address != email || len(email) > 254 || strings.HasSuffix(email, "@github.invalid") {
				return 0, "", errors.New("无效的 GitHub 邮箱")
			}
			return user.ID, email, nil
		}
	}
	return user.ID, "", nil
}
