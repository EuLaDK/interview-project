package requirement

import (
	"context"
	"errors"
	"log"
	"time"

	"gorm.io/gorm"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/project"
)

type IndexEvent struct {
	ID        string `json:"id"`
	ProjectID string `json:"project"`
	Code      string `json:"code"`
	Version   int    `json:"version"`
	Attempts  int    `json:"-"`
}

func deliver(db *gorm.DB, event IndexEvent) error {
	var receipt IndexEvent
	if err := aiclient.Post(db, "index", event, &receipt); err != nil {
		return err
	}
	if receipt.ID != event.ID || receipt.ProjectID != event.ProjectID || receipt.Code != event.Code || receipt.Version != event.Version {
		return errors.New("索引回执与事件不匹配")
	}
	return nil
}

// 领取和确认是两次短事务。进程崩溃后租约到期可重领，attempts 防止旧请求覆盖新的处理结果。
func DispatchIndex(db *gorm.DB, send func(context.Context, IndexEvent) error) (bool, error) {
	var e IndexEvent
	result := db.Raw(`WITH candidate AS (
 SELECT id FROM app.outbox WHERE sent_at IS NULL AND next_attempt<=now()
 AND (lease_until IS NULL OR lease_until<=now()) ORDER BY next_attempt,id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE app.outbox o SET attempts=attempts+1,lease_until=now()+interval '30 seconds'
 FROM candidate c WHERE o.id=c.id RETURNING o.id,o.project_id,o.code,o.version,o.attempts`).Scan(&e)
	if result.Error != nil || result.RowsAffected == 0 {
		return false, result.Error
	}
	if err := send(db.Statement.Context, e); err != nil {
		retry := db.Exec(`UPDATE app.outbox SET lease_until=NULL,next_attempt=now()+make_interval(secs=>LEAST(300,power(2,LEAST(attempts,9))))
 WHERE id=? AND attempts=? AND sent_at IS NULL`, e.ID, e.Attempts)
		return true, errors.Join(err, retry.Error)
	}
	return true, db.Transaction(func(tx *gorm.DB) error {
		done := tx.Exec("UPDATE app.outbox SET sent_at=now(),lease_until=NULL WHERE id=? AND attempts=? AND sent_at IS NULL", e.ID, e.Attempts)
		if done.Error != nil || done.RowsAffected == 0 {
			return done.Error
		}
		// 若较新事件先完成，迟到回执不得使进度倒退。
		return tx.Exec(`INSERT INTO app.index_progress(project_id,code,version) VALUES(?,?,?)
 ON CONFLICT(project_id,code) DO UPDATE SET version=GREATEST(app.index_progress.version,EXCLUDED.version)`, e.ProjectID, e.Code, e.Version).Error
	})
}

func IndexWorker(ctx context.Context, db *gorm.DB) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for range 10 {
				ok, err := DispatchIndex(db.WithContext(ctx), func(parent context.Context, event IndexEvent) error {
					// 后台任务没有登录请求，按已领取的数据库事件确定计量归属。
					return deliver(db.WithContext(project.WithID(parent, event.ProjectID)), event)
				})
				if err != nil {
					log.Printf("索引投递失败，将自动重试: %v", err)
					break
				}
				if !ok {
					break
				}
			}
		}
	}
}
