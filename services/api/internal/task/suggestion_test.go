package task

import "testing"

func TestAssignmentBalancesCurrentAndSuggestedTasks(test *testing.T) {
	members := []workload{{Email: "alice", Open: 1}, {Email: "bob"}}
	for _, want := range []string{"bob", "alice", "bob"} {
		if result := assign(members, "验证"); result.Assignee != want {
			test.Fatalf("建议负责人错误 %+v", result)
		}
	}
}

func TestRejectMismatchedChecks(test *testing.T) {
	first := 0
	result := breakdown{Implementation: "实施", Checks: []checkSuggestion{{Index: &first, Title: "验证"}}}
	if !result.valid(0) || result.valid(2) {
		test.Fatal("未按来源数量验证拆分建议")
	}
	result.Checks = append(result.Checks, result.Checks[0])
	if result.valid(2) {
		test.Fatal("同一条标准被重复使用")
	}
	result.Checks[0].Index = nil
	if result.valid(2) {
		test.Fatal("来源序号缺失时不能接受建议")
	}
}
