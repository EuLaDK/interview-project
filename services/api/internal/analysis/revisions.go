package analysis

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type revisionEvent struct {
	Revision      int64           `json:"revision"`
	Action        string          `json:"action"`
	CreatedAt     time.Time       `json:"createdAt"`
	Report        string          `json:"report,omitempty"`
	Versions      json.RawMessage `json:"versions,omitempty" gorm:"type:jsonb"`
	Kind          string          `json:"kind,omitempty"`
	Source        string          `json:"source,omitempty"`
	SourceVersion int             `json:"sourceVersion,omitempty"`
	Target        string          `json:"target,omitempty"`
	TargetVersion int             `json:"targetVersion,omitempty"`
}

// 用报告保存的知识版本作为起点。只读项目内的发布回执和两端编号，不返回审批人信息或原始备注。
func revisionHistory(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		conn := db.WithContext(ctx.Request.Context())
		pid := project.Current(conn)
		var bounds struct{ Start, End int64 }
		result := conn.Raw(`SELECT coalesce((a.report->>'knowledgeRevision')::bigint,0) AS start,
          p.knowledge_revision AS "end" FROM app.analyses a JOIN app.projects p ON p.id=a.project_id
          WHERE a.project_id=? AND 'A-'||a.id::text=?`, pid, ctx.Param("report")).Scan(&bounds)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected == 0 {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "报告不存在")
			return
		}
		// 先固定上限，查询期间发生的新发布留到下次刷新，避免日志比显示的版本号更新。
		if values, ok := ctx.GetQueryArray("before"); ok {
			before, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil || len(values) != 1 || before <= bounds.Start || before > bounds.End {
				httpapi.Fail(ctx, 400, "INVALID", "请指定本次分析之后的修订号")
				return
			}
			bounds.End = before - 1
		}
		items := []revisionEvent{}
		err := conn.Raw(`SELECT c.revision,c.action,c.created_at,'A-'||c.analysis_id::text AS report,
          a.receipt->'appliedVersions' AS versions,r.kind,r.source,r.source_version,r.target,r.target_version
          FROM app.knowledge_changes c
          LEFT JOIN app.approvals a ON a.project_id=c.project_id AND a.analysis_id=c.analysis_id
          LEFT JOIN app.relations r ON r.project_id=c.project_id AND r.id=c.relation_id
          WHERE c.project_id=? AND c.revision>? AND c.revision<=? ORDER BY c.revision DESC LIMIT 51`,
			pid, bounds.Start, bounds.End).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			var next int64
			if len(items) > 50 {
				items = items[:50]
				next = items[49].Revision
			}
			ctx.JSON(200, gin.H{"from": bounds.Start, "to": bounds.End, "items": items, "nextBefore": next, "incomplete": int64(len(items)) < bounds.End-bounds.Start})
		}
	}
}
