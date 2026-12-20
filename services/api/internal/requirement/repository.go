package requirement

import (
	"errors"
	"traceplan/api/internal/project"

	"gorm.io/gorm"
)

var ErrConflict = errors.New("requirement version changed")

// 对外只返回项目内编号。表里的 UUID 用来关联历史版本，用户无需知道它。
func Cards(db *gorm.DB) (map[string]project.Card, error) {
	var rows []Requirement
	if err := db.Where("project_id = ?", project.ID).Order("code").Find(&rows).Error; err != nil {
		return nil, err
	}
	cards := make(map[string]project.Card, len(rows))
	for _, row := range rows {
		cards[row.Code] = project.Card{ID: row.Code, Version: int(row.Version), Status: row.Status, Title: row.Title, Description: row.Description, Criteria: row.AcceptanceCriteria}
	}
	return cards, nil
}

func History(db *gorm.DB) ([]project.Card, error) {
	var versions []RequirementVersion
	err := db.Table("app.requirement_versions AS revisions").Select("revisions.*").Joins("JOIN app.requirements AS current ON revisions.requirement_id = current.id").Where("current.project_id = ? AND revisions.version < current.version", project.ID).Order("revisions.version DESC").Find(&versions).Error
	history := []project.Card{}
	for _, version := range versions {
		snapshot := version.Snapshot
		history = append(history, project.Card{ID: snapshot.Code, Version: int(version.Version), Status: snapshot.Status, Title: snapshot.Title, Description: snapshot.Description, Criteria: snapshot.AcceptanceCriteria})
	}
	return history, err
}

// 调用者传入事务 tx。更新当前行后再追加快照，任一步出错都会使整个事务回滚。
func Save(tx *gorm.DB, card project.Card) error {
	row := Requirement{Code: card.ID, Title: card.Title, Description: card.Description, AcceptanceCriteria: card.Criteria, Status: card.Status, Version: int64(card.Version)}
	if err := row.ProjectID.Scan(project.ID); err != nil {
		return err
	}
	if card.Version == 1 {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	} else {
		// 把版本条件放在 UPDATE 内，防止校验和写入之间另一位用户先保存。
		result := tx.Model(&row).Where("project_id = ? AND code = ? AND version = ? AND status = ?", project.ID, card.ID, card.Version-1, card.Status).Select("Title", "Description", "AcceptanceCriteria", "Version", "UpdatedAt").Updates(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrConflict
		}
		if err := tx.Select("id").Where("project_id = ? AND code = ?", project.ID, card.ID).First(&row).Error; err != nil {
			return err
		}
	}
	snapshot := Snapshot{Code: card.ID, Title: card.Title, Description: card.Description, AcceptanceCriteria: card.Criteria, Status: card.Status}
	return tx.Create(&RequirementVersion{RequirementID: row.ID, Version: int64(card.Version), Snapshot: snapshot}).Error
}
