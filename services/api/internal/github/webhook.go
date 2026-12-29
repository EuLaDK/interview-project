package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/task"
)

type pullEvent struct {
	Issue struct {
		Number  int64     `json:"number"`
		State   string    `json:"state"`
		Updated time.Time `json:"updated_at"`
	} `json:"issue"`
	Check      checkRun `json:"check_run"`
	Action     string   `json:"action"`
	Number     int64    `json:"number"`
	Repository struct {
		ID   int64  `json:"id"`
		Name string `json:"full_name"`
	} `json:"repository"`
	Pull struct {
		Merged bool      `json:"merged"`
		At     time.Time `json:"merged_at"`
	} `json:"pull_request"`
}

// 本机由服务端绑定一个项目和一个仓库。请求体不能决定写入哪个项目。
func RegisterWebhook(router *gin.Engine, db *gorm.DB) {
	secret := os.Getenv("TRACEPLAN_GITHUB_WEBHOOK_SECRET")
	project := os.Getenv("TRACEPLAN_GITHUB_PROJECT")
	name := os.Getenv("TRACEPLAN_GITHUB_REPOSITORY")
	repository, err := strconv.ParseInt(os.Getenv("TRACEPLAN_GITHUB_REPOSITORY_ID"), 10, 64)
	if secret == "" || project == "" || err != nil || repository < 1 || !pullLink.MatchString("https://github.com/"+name+"/pull/1") {
		return
	}
	router.POST("/api/v1/github/webhook", func(c *gin.Context) {
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 25<<20))
		if err != nil {
			c.Status(413)
			return
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		signature, ok := strings.CutPrefix(c.GetHeader("X-Hub-Signature-256"), "sha256=")
		digest, err := hex.DecodeString(signature)
		if !ok || err != nil || !hmac.Equal(digest, mac.Sum(nil)) {
			c.Status(401)
			return
		}
		delivery := c.GetHeader("X-GitHub-Delivery")
		var event pullEvent
		if !httpapi.Valid(delivery, 128) || json.Unmarshal(body, &event) != nil {
			c.Status(400)
			return
		}
		if event.Repository.ID != repository || !strings.EqualFold(event.Repository.Name, name) {
			c.Status(403)
			return
		}
		check := c.GetHeader("X-GitHub-Event") == "check_run" && event.Action == "completed"
		issue := c.GetHeader("X-GitHub-Event") == "issues" && (event.Action == "closed" || event.Action == "reopened" || event.Action == "opened")
		if !issue && !check && (c.GetHeader("X-GitHub-Event") != "pull_request" || event.Action != "closed" || !event.Pull.Merged) {
			c.Status(204)
			return
		}
		i := event.Issue
		if (issue && (i.Number < 1 || i.Updated.IsZero() || (i.State != "open" && i.State != "closed") || (event.Action == "closed") != (i.State == "closed"))) || (check && !event.Check.valid()) || (!issue && !check && (event.Number < 1 || event.Pull.At.IsZero())) {
			c.Status(400)
			return
		}
		url := fmt.Sprintf("https://github.com/%s/pull/%d", name, event.Number)
		err = db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			var pid string
			if err := tx.Raw("SELECT id FROM app.projects WHERE 'P-'||number=? FOR UPDATE", project).Scan(&pid).Error; err != nil {
				return err
			}
			if pid == "" {
				return gorm.ErrRecordNotFound
			}
			if issue {
				result := tx.Exec(`INSERT INTO app.github_issue_events(project_id,delivery_id,repository_id,issue_number,updated_at,state)
			 VALUES(?,?,?,?,?,?) ON CONFLICT DO NOTHING`, pid, delivery, repository, i.Number, i.Updated, i.State)
				if result.Error != nil || result.RowsAffected == 0 {
					return result.Error
				}
				return task.ApplyIssue(tx, pid, fmt.Sprintf("https://github.com/%s/issues/%d", name, i.Number), i.State, i.Updated)
			}
			if check {
				return event.Check.save(tx, pid, repository, name, delivery)
			}
			result := tx.Exec(`INSERT INTO app.github_merges(project_id,delivery_id,repository_id,pull_number,pull_url,merged_at)
			 VALUES(?,?,?,?,?,?) ON CONFLICT DO NOTHING`, pid, delivery, repository, event.Number, url, event.Pull.At)
			if result.Error != nil || result.RowsAffected == 0 {
				return result.Error
			}
			return markMerged(tx, pid, url)
		})
		if err == gorm.ErrRecordNotFound {
			c.Status(404)
			return
		}
		if !httpapi.DatabaseError(c, err) {
			c.Status(204)
		}
	})
}

// 只根据成员手动关联的 PR 匹配当前正式需求。合并使标准重新待验收，不产生通过结论。
func markMerged(tx *gorm.DB, pid, url string) error {
	return tx.Exec(`INSERT INTO app.acceptance_events(requirement_id,version,criterion,kind,note,pull_url)
	 SELECT DISTINCT r.id,r.version,e.criterion,'MERGE','PR 已合并，请负责人核对本项标准',m.pull_url
	 FROM app.requirements r JOIN app.acceptance_events e ON e.requirement_id=r.id AND e.version=r.version
	 JOIN app.github_merges m ON m.project_id=r.project_id AND lower(m.pull_url)=lower(e.pull_url)
	 WHERE r.project_id=? AND r.status='CONFIRMED' AND lower(e.pull_url)=lower(?)
	   AND e.kind IN ('CODE','TEST','CI','MANUAL')
	   AND NOT EXISTS(SELECT 1 FROM app.acceptance_events b WHERE b.requirement_id=r.id
	     AND b.version=r.version AND b.criterion=e.criterion AND b.kind='RETURN' AND b.id>e.id)
	 ON CONFLICT DO NOTHING`, pid, url).Error
}
