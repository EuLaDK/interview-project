package github

import (
	"fmt"
	"regexp"
	"time"

	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
)

type checkRun struct {
	ID  int64 `json:"id"`
	App struct {
		ID int64 `json:"id"`
	} `json:"app"`
	Name       string    `json:"name"`
	Head       string    `json:"head_sha"`
	Conclusion string    `json:"conclusion"`
	Completed  time.Time `json:"completed_at"`
	Pulls      []struct {
		Number int64 `json:"number"`
		Base   struct {
			Repo struct {
				ID int64 `json:"id"`
			} `json:"repo"`
		} `json:"base"`
	} `json:"pull_requests"`
}

var commitID = regexp.MustCompile(`^[a-f0-9]{40}$`)

func (r checkRun) valid() bool {
	return r.ID > 0 && r.App.ID > 0 && httpapi.Valid(r.Name, 255) && commitID.MatchString(r.Head) && !r.Completed.IsZero()
}

func (r checkRun) save(tx *gorm.DB, pid string, repository int64, name, delivery string) error {
	outcome := "UNKNOWN"
	switch r.Conclusion {
	case "success":
		outcome = "SUCCESS"
	case "failure", "timed_out", "startup_failure", "action_required":
		outcome = "FAILURE"
	}
	key := fmt.Sprintf("%s/%d/%s", r.Head, r.App.ID, r.Name)
	for _, p := range r.Pulls {
		if p.Number <= 0 || p.Base.Repo.ID != repository {
			continue
		}
		url := fmt.Sprintf("https://github.com/%s/pull/%d", name, p.Number)
		result := tx.Exec(`INSERT INTO app.github_checks AS old
          (project_id,repository_id,pull_url,delivery_id,run_id,check_key,name,head_sha,outcome,completed_at)
          VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(project_id,repository_id,pull_url,check_key) DO UPDATE
          SET delivery_id=excluded.delivery_id,run_id=excluded.run_id,outcome=excluded.outcome,completed_at=excluded.completed_at
          WHERE (old.run_id,old.completed_at)<(excluded.run_id,excluded.completed_at)`,
			pid, repository, url, delivery, r.ID, key, r.Name, r.Head, outcome, r.Completed)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			if err := attachChecks(tx, pid, url); err != nil {
				return err
			}
		}
	}
	return nil
}

// 自动检查无法代替测试覆盖。每个来源只追加一次，退回后不重放旧检查。
func attachChecks(tx *gorm.DB, pid, url string) error {
	return tx.Exec(`WITH linked AS (
	  SELECT DISTINCT r.id,r.version,e.criterion,e.pull_url
	  FROM app.requirements r JOIN app.acceptance_events e ON e.requirement_id=r.id AND e.version=r.version
	  WHERE r.project_id=? AND r.status='CONFIRMED' AND lower(e.pull_url)=lower(?) AND e.author IS NOT NULL
	    AND NOT EXISTS (SELECT 1 FROM app.acceptance_events b WHERE b.requirement_id=r.id
	      AND b.version=r.version AND b.criterion=e.criterion AND b.kind='RETURN' AND b.id>e.id)
	)
	INSERT INTO app.acceptance_events(requirement_id,version,criterion,kind,note,pull_url,outcome,check_key,check_run)
	SELECT DISTINCT l.id,l.version,l.criterion,'CI',c.name||' · '||left(c.head_sha,12),c.pull_url,c.outcome,c.check_key,c.run_id
	FROM linked l JOIN app.github_checks c ON c.project_id=? AND lower(c.pull_url)=lower(l.pull_url)
	WHERE NOT EXISTS (SELECT 1 FROM app.acceptance_events a WHERE a.requirement_id=l.id AND a.version=l.version
	  AND a.criterion=l.criterion AND a.pull_url=c.pull_url AND a.check_key=c.check_key AND a.check_run=c.run_id AND a.outcome=c.outcome)`,
		pid, url, pid).Error
}
