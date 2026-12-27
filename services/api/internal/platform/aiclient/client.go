package aiclient

import (
	"errors"
	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

func Analyze(db *gorm.DB, proposal string, sources map[string]string, target string, invitation bool) ([]project.Finding, error) {
	var findings []project.Finding
	err := Post(db, "analyze", map[string]any{"proposedDescription": proposal, "sources": sources, "target": target, "invitation": invitation}, &findings)
	if errors.Is(err, errRejected) && invitation {
		return nil, errors.New("请输入「新发邀请链接有效期为 24 小时。」支持 1 至 48 小时。")
	}
	if err != nil && !errors.Is(err, errInvalidResponse) {
		return nil, errors.New("无法连接 Python 分析服务，请启动后重试")
	}
	if err != nil || findings == nil || (invitation && len(findings) != 3) {
		return nil, errors.New("分析未返回完整依据")
	}
	return findings, nil
}
