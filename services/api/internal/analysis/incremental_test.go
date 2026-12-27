package analysis

import (
	"testing"
	"traceplan/api/internal/project"
)

func TestIncrementalInputs(t *testing.T) {
	cards := map[string]project.Card{"A": {Version: 1}, "B": {Version: 3}, "C": {Version: 1}, "D": {Version: 2}}
	old := ruleInputs{Versions: map[string]int{"A": 1, "B": 2, "D": 2, "X": 1}, Findings: []project.Finding{
		{Source: "A", Quote: "原文", Kind: "CONFLICT"}, {Source: "B", Quote: "旧版"}, {Source: "D", Quote: "不符"}, {Source: "X", Quote: "已经删除"},
	}}
	delta, retained := splitInputs(map[string]string{"A": "原文", "B": "改版", "C": "新增", "D": "实际内容"}, cards, old)
	if len(retained) != 1 || retained[0].Source != "A" || len(delta) != 3 || delta["B"] != "改版" || delta["C"] != "新增" || delta["D"] != "实际内容" {
		t.Fatalf("来源增量有误 %+v %+v", delta, retained)
	}
}

func TestIncrementalRiskStillRequiresAnswer(t *testing.T) {
	cards := map[string]project.Card{"REQ-001": {ID: "REQ-001", Version: 1, Status: "CONFIRMED"}, "REQ-002": {ID: "REQ-002", Version: 1, Status: "CONFIRMED", Description: "仅接受邮箱"}}
	report := project.Report{Requirement: "REQ-001", Proposal: "只允许手机号登录"}
	old := ruleInputs{Rules: ruleVersion, Versions: map[string]int{"REQ-002": 1}, Findings: []project.Finding{
		{Source: "REQ-002", Quote: "仅接受邮箱", Kind: "CONFLICT", Reason: "登录方式冲突", Decision: "不应沿用", Reviewer: "旧审批人"},
	}}
	if err := analyze(nil, &report, cards, false, &old); err != nil {
		t.Fatal(err)
	}
	if report.Status != "WAITING" || report.Findings[0].Decision != "" || report.Findings[0].Reviewer != "" || len(report.Groups[0].Blocked) != 1 {
		t.Fatal("复用规则结果不能绕过人工答复")
	}
}
