package analysis

import (
	"errors"
	"testing"
	"time"
	"traceplan/api/internal/platform/aiclient"
	"traceplan/api/internal/project"
	"traceplan/api/internal/workspace"
)

func TestRetrySchedule(t *testing.T) {
	now := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	job := project.Report{Proposal: "待核对的正文"}
	for i, delay := range []time.Duration{5 * time.Second, 20 * time.Second} {
		job.Attempts = i + 1
		retryFailure(&job, aiclient.ErrUnavailable, now)
		if job.Status != "QUEUED" || job.RetryAt == nil || !job.RetryAt.Equal(now.Add(delay)) {
			t.Fatalf("退避时间错误 %+v", job)
		}
	}
	job.Attempts = 3
	retryFailure(&job, aiclient.ErrUnavailable, now)
	if job.Status != "PAUSED" || job.RetryAt != nil || job.Proposal != "待核对的正文" {
		t.Fatal("重试上限未暂停或原文丢失")
	}
	job.Attempts = 1
	for reason, err := range map[string]error{"BUDGET": workspace.ErrBudget, "POLICY": workspace.ErrPolicy, "BILLING": workspace.ErrReservation} {
		retryFailure(&job, err, now)
		if job.Status != "PAUSED" || job.PauseReason != reason || job.RetryAt != nil || job.Proposal != "待核对的正文" {
			t.Fatalf("未按授权或预算原因暂停 %+v", job)
		}
	}
	retryFailure(&job, errors.New("原文不符"), now)
	if job.Status != "FAILED" || job.RetryAt != nil {
		t.Fatal("输入错误不能自动重试")
	}
}
