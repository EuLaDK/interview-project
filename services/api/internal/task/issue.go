package task

import (
	"errors"
	"gorm.io/gorm"
	"regexp"
	"strings"
	"time"
	"traceplan/api/internal/project"
)

var issueLink = regexp.MustCompile(`^https://github\.com/[a-zA-Z0-9-]{1,39}/[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,99}/issues/[1-9][0-9]{0,17}$`)
var errIssueURL = errors.New("请填写完整的 GitHub Issue 地址")
var errIssueTaken = errors.New("该 Issue 已关联其他任务")

func linkIssue(tx *gorm.DB, id int64, url *string) error {
	if url == nil {
		return nil
	}
	link := strings.TrimSpace(*url)
	pid := project.Current(tx)
	if link != "" {
		if !issueLink.MatchString(link) {
			return errIssueURL
		}
		var taken bool
		if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM app.tasks WHERE project_id=? AND id<>? AND lower(issue_url)=lower(?))", pid, id, link).Scan(&taken).Error; err != nil {
			return err
		}
		if taken {
			return errIssueTaken
		}
	}
	return tx.Exec(`UPDATE app.tasks SET issue_url=NULLIF(?,''),issue_state=NULL,issue_updated_at=NULL,issue_local_change=false
 WHERE project_id=? AND id=? AND lower(issue_url) IS DISTINCT FROM lower(NULLIF(?,''))`, link, pid, id, link).Error
}

// 调用方在项目锁内验签、去重。仅同步完成状态，保留本地排期、来源和验收结论。
func ApplyIssue(tx *gorm.DB, pid, url, state string, at time.Time) error {
	tx = tx.WithContext(project.WithID(tx.Statement.Context, pid))
	var row struct {
		ID               int64
		Status           string
		IssueLocalChange bool
	}
	if err := tx.Raw(`UPDATE app.tasks SET issue_state=?,issue_updated_at=?,version=version+1
 WHERE project_id=? AND lower(issue_url)=lower(?) AND (issue_updated_at IS NULL OR issue_updated_at<?)
 RETURNING id,status,issue_local_change`, state, at, pid, url, at).Scan(&row).Error; err != nil || row.ID == 0 {
		return err
	}
	if (row.Status == "已完成") == (state == "closed") {
		return tx.Exec("UPDATE app.tasks SET issue_local_change=false WHERE project_id=? AND id=?", pid, row.ID).Error
	}
	if row.IssueLocalChange {
		return nil
	}
	target := "待处理"
	if state == "closed" {
		target = "已完成"
	}
	// 依赖阻塞时只撤销状态变动，保留远端快照供成员核对。
	err := tx.Transaction(func(inner *gorm.DB) error {
		if err := inner.Exec("UPDATE app.tasks SET status=? WHERE project_id=? AND id=?", target, pid, row.ID).Error; err != nil {
			return err
		}
		return updateDependencies(inner, row.ID, nil)
	})
	if err == errBlocked {
		return nil
	}
	return err
}
