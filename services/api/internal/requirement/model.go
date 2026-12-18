package requirement

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// 当前需求表：app.requirements
type Requirement struct {
	ID                 pgtype.UUID `gorm:"type:uuid;primaryKey" json:"id"` // 内部主键
	ProjectID          pgtype.UUID `gorm:"type:uuid;not null" json:"project_id"`
	Code               string      `gorm:"type:text;not null" json:"code"` // 对外编号
	Title              string      `gorm:"type:text;not null" json:"title"`
	Description        string      `gorm:"type:text;not null" json:"description"`
	AcceptanceCriteria []string    `grom:"type:jsonb;serializer:json;not null" json:"acceptance_criteria"` // 有序数组
	Status             string      `gorm:"type:text;not null" json:"status"`
	Version            int64       `gorm:"not null" json:"version"` // 版本号
	UpdatedAt          time.Time   `gorm:"not null" json:"updated_at"`
}

func (Requirement) TableName() string {
	return "app.requirements"
}

// 历史快照表：app.requirement_vresions
type RequirementVesion struct {
	RequirementID pgtype.UUID  `gorm:"type:uuid;primaryKey;autoIncrement:false" json:"requirement_id"`
	Version       int64        `gorm:"primaryKey;autoIncrement:false" json:"version"`
	Snapshot      Snapshot     `gorm:"type:jsonb;serializer:json;not null" json:"snapshot"`
	EditedBy      *pgtype.UUID `gorm:"type:uuid" json:"edited_by,omitempty"`
	RecordedAt    time.Time    `gorm:"not null" json:"reacord_at"`
	GroupId       *pgtype.UUID `gorm:"type:uuid" json:"group_id,omitempty"`
	GroupVersion  *int64       `grom:"type:bigint" json:"group_version,omitempty"`
}

func (RequirementVesion) TableName() string {
	return "app.requirement_versions"
}

// Snapshot 存在jsonb里的快照结构
type Snapshot struct {
	Code               string   `json:"code"`
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	Status             string   `json:"status"`
}
