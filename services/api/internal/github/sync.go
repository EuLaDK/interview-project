package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type issueClient struct {
	token, name, code string
	repository        int64
	client            http.Client
}

type remoteIssue struct {
	URL     string          `json:"html_url"`
	Updated time.Time       `json:"updated_at"`
	State   string          `json:"state"`
	Pull    json.RawMessage `json:"pull_request"`
}

var errRemote = errors.New("无法确认 GitHub 状态，请核对仓库授权及 Issue 后再试")
var errSyncConflict = errors.New("任务或 Issue 已变化，请重新核对")
var errOwner = errors.New("仅项目负责人可向 GitHub 同步")

func (g *issueClient) request(ctx context.Context, method, path, body string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com/repos/"+g.name+path, strings.NewReader(body))
	if err != nil {
		return errRemote
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return errRemote
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out) != nil {
		return errRemote
	}
	return nil
}

func (g *issueClient) issue(ctx context.Context, url, state string) (remoteIssue, error) {
	var item remoteIssue
	prefix := "https://github.com/" + g.name + "/issues/"
	if len(url) <= len(prefix) || !strings.EqualFold(url[:len(prefix)], prefix) {
		return item, errSyncConflict
	}
	number := url[len(prefix):]
	if n, err := strconv.ParseUint(number, 10, 63); err != nil || n == 0 {
		return item, errSyncConflict
	}
	method, body := "GET", ""
	if state != "" {
		method, body = "PATCH", `{"state":"`+state+`"}`
	}
	if g.request(ctx, method, "/issues/"+number, body, &item) != nil || len(item.Pull) != 0 || !strings.EqualFold(item.URL, url) || item.Updated.IsZero() || (item.State != "closed" && item.State != "open") {
		return item, errRemote
	}
	return item, nil
}

func RegisterIssueSync(api *gin.RouterGroup, db *gorm.DB, transport http.RoundTripper) {
	g := issueClient{token: os.Getenv("TRACEPLAN_GITHUB_ISSUES_TOKEN"), name: os.Getenv("TRACEPLAN_GITHUB_REPOSITORY"), code: os.Getenv("TRACEPLAN_GITHUB_PROJECT"), client: http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	g.repository, _ = strconv.ParseInt(os.Getenv("TRACEPLAN_GITHUB_REPOSITORY_ID"), 10, 64)
	webhook := os.Getenv("TRACEPLAN_GITHUB_WEBHOOK_SECRET") != ""
	reader := g
	reader.token = os.Getenv("TRACEPLAN_GITHUB_PULLS_TOKEN")
	bound := func(c *gin.Context) bool {
		return g.repository > 0 && c.Param("project") == g.code && pullLink.MatchString("https://github.com/"+g.name+"/pull/1")
	}
	api.GET("/github/connection", func(c *gin.Context) {
		if c.GetString("role") != "Owner" {
			httpapi.Fail(c, 403, "FORBIDDEN", "仅项目负责人可查看仓库配置")
			return
		}
		if !bound(c) {
			c.JSON(200, gin.H{"configured": false})
			return
		}
		c.JSON(200, gin.H{"configured": true, "repository": g.name, "repositoryId": strconv.FormatInt(g.repository, 10), "webhook": webhook, "issueSync": g.token != "", "readCode": reader.token != ""})
	})
	api.GET("/github/pulls/:number/files", reader.pullFiles(db, bound))
	api.POST("/tasks/:id/issue-sync", func(c *gin.Context) {
		if c.GetString("role") != "Owner" {
			httpapi.Fail(c, 403, "FORBIDDEN", errOwner.Error())
			return
		}
		if g.token == "" || !bound(c) {
			httpapi.Fail(c, 403, "DISABLED", "当前项目未启用 GitHub Issue 写入授权")
			return
		}
		input, ok := httpapi.Bind[struct {
			ExpectedVersion int
			ConfirmState    string
		}](c)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		refresh := input.ConfirmState == "refresh"
		if err != nil || id <= 0 || input.ExpectedVersion <= 0 || (!refresh && input.ConfirmState != "open" && input.ConfirmState != "closed") {
			httpapi.Fail(c, 400, "INVALID", "请确认任务版本与目标状态")
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 6*time.Second)
		defer cancel()
		conn := db.WithContext(ctx)
		pid := project.Current(conn)
		var url string
		if httpapi.DatabaseError(c, conn.Raw("SELECT issue_url FROM app.tasks WHERE project_id=? AND id=? AND version=?", pid, id, input.ExpectedVersion).Scan(&url).Error) {
			return
		}
		if url == "" {
			httpapi.Fail(c, 409, "CHANGED", errSyncConflict.Error())
			return
		}
		var repo struct{ ID int64 }
		if g.request(ctx, "GET", "", "", &repo) != nil || repo.ID != g.repository {
			httpapi.Fail(c, 502, "GITHUB", errRemote.Error())
			return
		}
		item, err := g.issue(ctx, url, "")
		if err == nil {
			err = conn.Transaction(func(tx *gorm.DB) error {
				var role string
				if err := tx.Raw("SELECT role FROM app.project_members WHERE project_id=? AND user_id=? FOR SHARE", pid, c.GetString("userID")).Scan(&role).Error; err != nil {
					return err
				}
				if role != "Owner" {
					return errOwner
				}
				var row struct {
					Status, IssueState string
					IssueUpdatedAt     time.Time
				}
				if err := tx.Raw("SELECT status,issue_state,issue_updated_at FROM app.tasks WHERE project_id=? AND id=? AND version=? AND issue_url=? FOR UPDATE", pid, id, input.ExpectedVersion, url).Scan(&row).Error; err != nil {
					return err
				}
				if row.Status == "" || (!refresh && (row.Status == "已完成") != (input.ConfirmState == "closed")) || item.Updated.Before(row.IssueUpdatedAt) {
					return errSyncConflict
				}
				if !refresh && item.State != input.ConfirmState {
					if row.IssueState != item.State || !row.IssueUpdatedAt.Equal(item.Updated) {
						return errSyncConflict
					}
					updated, err := g.issue(ctx, url, input.ConfirmState)
					if err != nil || updated.State != input.ConfirmState || updated.Updated.Before(item.Updated) {
						return errRemote
					}
					item = updated
				}
				different := (row.Status == "已完成") != (item.State == "closed")
				return tx.Exec("UPDATE app.tasks SET issue_state=?,issue_updated_at=?,issue_local_change=?,version=version+1 WHERE project_id=? AND id=?", item.State, item.Updated, different, pid, id).Error
			})
		}
		switch err {
		case errRemote:
			httpapi.Fail(c, 502, "GITHUB", err.Error())
		case errOwner:
			httpapi.Fail(c, 403, "FORBIDDEN", err.Error())
		case errSyncConflict:
			httpapi.Fail(c, 409, "CHANGED", err.Error())
		default:
			if !httpapi.DatabaseError(c, err) {
				c.JSON(200, gin.H{"state": item.State})
			}
		}
	})
}
