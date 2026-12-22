package requirement

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type indexStatus struct {
	Code        string     `json:"code"`
	Version     int        `json:"version"`
	Indexed     int        `json:"indexed"`
	Attempts    int        `json:"attempts"`
	State       string     `json:"state"`
	NextAttempt *time.Time `json:"nextAttempt,omitempty"`
}

func registerIndexStatus(api *gin.RouterGroup, db *gorm.DB) {
	group := api.Group("/index-status", func(c *gin.Context) {
		if !permission.CanApprove(c.GetString("role")) {
			httpapi.Fail(c, 403, "FORBIDDEN", "仅项目负责人和管理员可管理索引")
		}
	})
	group.GET("", func(c *gin.Context) {
		conn := db.WithContext(c.Request.Context())
		items := []indexStatus{}
		// 对照当前正式版本，避免把历史事件的重试当成最新索引的故障。
		err := conn.Raw(`SELECT r.code,r.version,coalesce(p.version,0) AS indexed,coalesce(o.attempts,0) AS attempts,
 CASE WHEN p.version>=r.version THEN 'READY'
 WHEN o.id IS NULL OR o.sent_at IS NOT NULL THEN 'MISSING'
 WHEN o.lease_until>now() THEN 'RUNNING'
 WHEN o.next_attempt>now() THEN 'BACKOFF' ELSE 'QUEUED' END AS state,
 CASE WHEN o.sent_at IS NULL AND o.next_attempt>now() THEN o.next_attempt END AS next_attempt
 FROM app.requirements r LEFT JOIN app.index_progress p ON p.project_id=r.project_id AND p.code=r.code
 LEFT JOIN app.outbox o ON o.project_id=r.project_id AND o.code=r.code AND o.version=r.version AND o.kind='requirement.published'
 WHERE r.project_id=? AND r.status='CONFIRMED' ORDER BY r.code`, project.Current(conn)).Scan(&items).Error
		if !httpapi.DatabaseError(c, err) {
			c.JSON(200, items)
		}
	})
	group.POST("/:code/retry", func(c *gin.Context) {
		input, ok := httpapi.Bind[struct{ Version int }](c)
		if !ok {
			return
		}
		conn := db.WithContext(c.Request.Context())
		// 仅提前尚在退避的投递，不清零次数、不抢占有效租约，也不重新执行审批。
		result := conn.Exec(`UPDATE app.outbox o SET next_attempt=now()
 FROM app.requirements r WHERE o.project_id=? AND o.code=? AND o.version=? AND o.kind='requirement.published'
 AND r.project_id=o.project_id AND r.code=o.code AND r.version=o.version AND r.status='CONFIRMED'
 AND o.sent_at IS NULL AND o.next_attempt>now() AND (o.lease_until IS NULL OR o.lease_until<=now())`, project.Current(conn), c.Param("code"), input.Version)
		if httpapi.DatabaseError(c, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(c, 409, "INDEX_CHANGED", "索引状态已变化，请刷新进度")
			return
		}
		c.JSON(202, gin.H{"state": "QUEUED"})
	})
}
