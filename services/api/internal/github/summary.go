package github

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type fact struct {
	Kind    string `json:"kind"`
	Outcome string `json:"outcome"`
}

type signal struct {
	Index  *int   `json:"index"`
	Signal string `json:"signal"`
}

func validSignals(items []signal, count int) bool {
	if len(items) != count {
		return false
	}
	for index, item := range items {
		if item.Index == nil || *item.Index != index {
			return false
		}
		// 只允许证据分类。即使分析服务返回 PASS，也不能生成验收结论。
		switch item.Signal {
		case "EMPTY", "FAILED_CHECK", "CI_ONLY", "UNCERTAIN", "MANUAL_REVIEW", "TESTED", "PARTIAL", "CODE_ONLY":
		default:
			return false
		}
	}
	return true
}

// 在同一个数据库快照中按标准切分退回轮次。每个 PR 的代码、测试、CI 和人工验证分别保留最新记录。
const currentEvidence = `WITH source AS (
 SELECT id,version,jsonb_array_length(acceptance_criteria) AS total FROM app.requirements
 WHERE project_id=? AND code=? AND version=? AND status='CONFIRMED'
), history AS (
 SELECT e.*,max(e.id) FILTER (WHERE kind='RETURN') OVER (PARTITION BY criterion) AS returned
 FROM source s JOIN app.acceptance_events e ON e.requirement_id=s.id AND e.version=s.version
), latest AS (
 SELECT DISTINCT ON (criterion,pull_url,kind,check_key) criterion,pull_url,kind,outcome
 FROM history WHERE id>coalesce(returned,0) AND kind NOT IN ('PASS','RETURN','MERGE')
 ORDER BY criterion,pull_url,kind,check_key,id DESC
)
SELECT s.total,coalesce((SELECT max(id) FROM history),0) AS last_id,l.*
FROM source s LEFT JOIN latest l ON true ORDER BY l.criterion,l.pull_url,l.kind`

func summarizeAcceptance(db *gorm.DB) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		version, err := strconv.Atoi(ctx.Query("version"))
		if err != nil || version < 1 {
			httpapi.Fail(ctx, 400, "INVALID", "请指定需求版本")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		pid, code := project.Current(conn), ctx.Param("id")
		var rows []struct {
			Total, Criterion       int
			LastID                 int64
			PullURL, Kind, Outcome string
		}
		if httpapi.DatabaseError(ctx, conn.Raw(currentEvidence, pid, code, version).Scan(&rows).Error) {
			return
		}
		if len(rows) == 0 {
			httpapi.Fail(ctx, 409, "STALE", "请切换到当前正式版本")
			return
		}
		lastID := rows[0].LastID
		criteria := make([][][]fact, rows[0].Total)
		for index := range criteria {
			criteria[index] = [][]fact{}
		}
		// 排序后的同一 PR 在数组里相邻。只传分组，不传仓库地址、备注和人员名单。
		for index, row := range rows {
			if row.Kind == "" {
				continue
			}
			if row.Criterion < 0 || row.Criterion >= len(criteria) {
				httpapi.Fail(ctx, 409, "STALE", "标准编号和证据不匹配")
				return
			}
			groups := criteria[row.Criterion]
			if len(groups) == 0 || rows[index-1].PullURL != row.PullURL {
				groups = append(groups, []fact{})
			}
			last := len(groups) - 1
			groups[last] = append(groups[last], fact{row.Kind, row.Outcome})
			criteria[row.Criterion] = groups
		}
		var items []signal
		if err := aiclient.Post(conn, "acceptance/summary", gin.H{"criteria": criteria}, &items); err != nil || !validSignals(items, len(criteria)) {
			httpapi.Fail(ctx, 502, "UNAVAILABLE", "证据汇总暂不可用，可继续手动核对")
			return
		}
		// 调用 Python 时不持有行锁。返回前复查成员资格、版本和最新事件编号。
		var fresh bool
		err = conn.Raw(`SELECT EXISTS (SELECT 1 FROM app.requirements r
          JOIN app.project_members m ON m.project_id=r.project_id AND m.user_id=?
          WHERE r.project_id=? AND r.code=? AND r.version=? AND r.status='CONFIRMED'
          AND NOT EXISTS (SELECT 1 FROM app.acceptance_events e WHERE e.requirement_id=r.id AND e.version=r.version AND e.id>?))`,
			ctx.GetString("userID"), pid, code, version, lastID).Scan(&fresh).Error
		if httpapi.DatabaseError(ctx, err) {
			return
		}
		if !fresh {
			httpapi.Fail(ctx, 409, "STALE", "权限、版本或验收记录已更新，请刷新后重新汇总")
			return
		}
		ctx.JSON(200, gin.H{"lastId": lastID, "items": items})
	}
}
