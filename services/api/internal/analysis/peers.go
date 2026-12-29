package analysis

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"slices"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type peerRisk struct {
	Report string `json:"reportId"`
	Group  string `json:"groupId"`
	Code   string `json:"code"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// 组间核对使用同批最新提案，不进入正式来源、问题清单或可发布内容。
func peerReview(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		tx := db.WithContext(c.Request.Context())
		pid := project.Current(tx)
		var raw []string
		const snapshot = `SELECT DISTINCT ON (a.report->>'groupId') a.report::text
 FROM app.analyses a JOIN app.analyses origin ON origin.project_id=a.project_id
 AND origin.report->>'batchId'=a.report->>'batchId'
 JOIN app.project_members m ON m.project_id=a.project_id AND m.user_id=? AND m.role<>'Viewer'
 WHERE a.project_id=? AND 'A-'||origin.id=? ORDER BY a.report->>'groupId',a.id DESC`
		read := func(out *[]string) error {
			return tx.Raw(snapshot, c.GetString("userID"), pid, c.Param("report")).Scan(out).Error
		}
		if httpapi.DatabaseError(c, read(&raw)) {
			return
		}
		sources := map[string]string{}
		peers := map[string]project.Report{}
		var target project.Report
		for _, row := range raw {
			var item project.Report
			if httpapi.DatabaseError(c, json.Unmarshal([]byte(row), &item)) {
				return
			}
			if item.ID == c.Param("report") {
				target = item
				continue
			}
			if item.Status != "READY" && item.Status != "WAITING" {
				continue
			}
			sources[item.Requirement] = item.Proposal
			peers[item.Requirement] = item
		}
		if len(raw) == 0 {
			httpapi.Fail(c, 404, "NOT_FOUND", "找不到本批次")
			return
		}
		if target.Status != "READY" && target.Status != "WAITING" {
			httpapi.Fail(c, 409, "STALE", "请打开当前组最新的待核实或待审批报告")
			return
		}
		risks := []peerRisk{}
		if len(sources) > 0 {
			findings, err := aiclient.Analyze(aiclient.WithReport(tx, target.ID, 0), target.Proposal, sources, target.Requirement, false)
			if err != nil {
				httpapi.Fail(c, 503, "UNAVAILABLE", "暂时无法核对同批提案")
				return
			}
			for _, f := range findings {
				other, ok := peers[f.Source]
				if !ok || f.Quote != other.Proposal || !httpapi.Valid(f.Reason, 1000) || (f.Kind != "REFERENCE" && f.Kind != "CONFLICT" && f.Kind != "UNCERTAIN") {
					httpapi.Fail(c, 502, "INVALID", "无法核实组间分析结果")
					return
				}
				risks = append(risks, peerRisk{other.ID, other.GroupID, other.Requirement, f.Kind, f.Reason})
				delete(peers, f.Source)
			}
		}
		var latest []string
		if httpapi.DatabaseError(c, read(&latest)) {
			return
		}
		if !slices.Equal(raw, latest) {
			httpapi.Fail(c, 409, "STALE", "批次内容或权限已变化，请重新核对")
			return
		}
		c.JSON(200, gin.H{"checked": len(sources), "risks": risks})
	}
}
