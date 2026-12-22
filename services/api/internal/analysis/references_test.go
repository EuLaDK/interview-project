package analysis

import (
	"strings"
	"testing"

	"traceplan/api/internal/project"
)

func TestReferencePaths(t *testing.T) {
	target := project.Card{ID: "REQ-001", Description: "[REQ-002]", Status: "CONFIRMED"}
	links := referenceReasons(target, "[REQ-002] [REQ-099]", map[string]string{
		"REQ-002": "[REQ-001] [REQ-001] [REQ-003]",
		"REQ-003": "[REQ-001]",
		"REQ-004": "[REQ-003] [REQ-002]",
		"REQ-005": "[REQ-004]",
		"REQ-006": "[REQ-099] [REQ-0010]",
	})
	if len(links) != 3 || !strings.Contains(links["REQ-002"], "保留引用") ||
		strings.Count(links["REQ-002"], "反向引用") != 1 ||
		!strings.Contains(links["REQ-004"], "REQ-004 → REQ-002 → REQ-001") {
		t.Fatalf("路径去重、深度或可见范围错误 %v", links)
	}
	risk := project.Finding{Source: "REQ-004", Kind: "CONFLICT", Question: "review-REQ-004", Reason: "额度不符"}
	items := mergeReferences([]project.Finding{risk}, links, map[string]project.Card{})
	if len(items) != 3 || items[0].Kind != risk.Kind || items[0].Question != risk.Question ||
		!strings.HasPrefix(items[0].Reason, "额度不符 间接引用") {
		t.Fatalf("合并路径后风险信息错误 %+v", items)
	}
}
