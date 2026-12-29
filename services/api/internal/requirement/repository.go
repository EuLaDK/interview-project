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
	if err := db.Where("project_id = ?", project.Current(db)).Order("code").Find(&rows).Error; err != nil {
		return nil, err
	}
	cards := make(map[string]project.Card, len(rows))
	for _, row := range rows {
		cards[row.Code] = project.Card{ID: row.Code, Version: int(row.Version), Status: row.Status, Title: row.Title, Description: row.Description, Criteria: row.AcceptanceCriteria}
	}
	return cards, nil
}

// 交付进度随任务和验收变化，独立于审批生效的正文快照。仅供当前版本的读接口使用。
func Delivery(db *gorm.DB, cards map[string]project.Card) error {
	var rows []struct {
		Code            string
		Version, Passed int
		Started         bool
	}
	err := db.Raw(`WITH latest AS (
 SELECT DISTINCT ON (e.requirement_id,e.criterion) e.requirement_id,e.kind
 FROM app.requirements r JOIN app.acceptance_events e ON e.requirement_id=r.id AND e.version=r.version
 WHERE r.project_id=? AND e.criterion>=0 AND e.criterion<jsonb_array_length(r.acceptance_criteria)
 ORDER BY e.requirement_id,e.criterion,e.id DESC
 ), started AS (
 SELECT DISTINCT project_id,code,source_version FROM app.tasks WHERE project_id=? AND status<>'待处理'
 )
 SELECT r.code,r.version,count(*) FILTER(WHERE l.kind='PASS') AS passed,
 (count(l.kind)>0 OR s.code IS NOT NULL) AS started
 FROM app.requirements r LEFT JOIN latest l ON l.requirement_id=r.id
 LEFT JOIN started s ON s.project_id=r.project_id AND s.code=r.code AND s.source_version=r.version
 WHERE r.project_id=? AND r.status='CONFIRMED' GROUP BY r.id,s.code`, project.Current(db), project.Current(db), project.Current(db)).Scan(&rows).Error
	if err != nil {
		return err
	}
	for _, row := range rows {
		card := cards[row.Code]
		if card.Version != row.Version {
			continue
		}
		card.Delivery = "CONFIRMED"
		card.Passed = row.Passed
		if row.Started {
			card.Delivery = "IN_PROGRESS"
		}
		if row.Passed > 0 && row.Passed == len(card.Criteria) {
			card.Delivery = "COMPLETED"
		}
		cards[row.Code] = card
	}
	return nil
}

func (version RequirementVersion) card() project.Card {
	snapshot := version.Snapshot
	return project.Card{ID: snapshot.Code, Version: int(version.Version), Status: snapshot.Status, Title: snapshot.Title, Description: snapshot.Description, Criteria: snapshot.AcceptanceCriteria}
}

func History(db *gorm.DB) ([]project.Card, error) {
	var versions []RequirementVersion
	err := db.Table("app.requirement_versions AS revisions").Select("revisions.*").Joins("JOIN app.requirements AS current ON revisions.requirement_id = current.id").Where("current.project_id = ? AND revisions.version < current.version", project.Current(db)).Order("revisions.version DESC").Find(&versions).Error
	history := []project.Card{}
	for _, version := range versions {
		history = append(history, version.card())
	}
	return history, err
}

// 调用者传入事务 tx。更新当前行后再追加快照，任一步出错都会使整个事务回滚。
func Save(tx *gorm.DB, card project.Card) error {
	return saveRevision(tx, card, card.Status)
}

// 发布和编辑复用快照逻辑。WHERE 检查的是旧状态，SET 写入审批后的正式状态。
func Publish(tx *gorm.DB, card project.Card) error {
	if card.Status == "DEPRECATED" {
		return ErrConflict
	}
	previous := card.Status
	card.Status = "CONFIRMED"
	if err := saveRevision(tx, card, previous); err != nil {
		return err
	}
	// 不在审批事务里等待索引服务。事务回滚时，待发事件也随快照一起撤销。
	return tx.Exec("INSERT INTO app.outbox(project_id,code,version) VALUES(?,?,?)", project.Current(tx), card.ID, card.Version).Error
}

func Retire(tx *gorm.DB, card project.Card) error {
	if card.Status != "CONFIRMED" {
		return ErrConflict
	}
	card.Status = "DEPRECATED"
	if err := saveRevision(tx, card, "CONFIRMED"); err != nil {
		return err
	}
	// index_input 对废弃版本不投影正文，消费者会清除旧索引并记录最新版本。
	return tx.Exec("INSERT INTO app.outbox(project_id,code,version,kind) VALUES(?,?,?,'requirement.deprecated')", project.Current(tx), card.ID, card.Version).Error
}

func saveRevision(tx *gorm.DB, card project.Card, previous string) error {
	row := Requirement{Code: card.ID, Title: card.Title, Description: card.Description, AcceptanceCriteria: card.Criteria, Status: card.Status, Version: int64(card.Version)}
	if err := row.ProjectID.Scan(project.Current(tx)); err != nil {
		return err
	}
	if card.Version == 1 {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	} else {
		// 把版本条件放在 UPDATE 内，防止校验和写入之间另一位用户先保存。
		result := tx.Model(&row).Where("project_id = ? AND code = ? AND version = ? AND status = ?", project.Current(tx), card.ID, card.Version-1, previous).Select("Title", "Description", "AcceptanceCriteria", "Status", "Version", "UpdatedAt").Updates(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrConflict
		}
		if err := tx.Select("id").Where("project_id = ? AND code = ?", project.Current(tx), card.ID).First(&row).Error; err != nil {
			return err
		}
	}
	snapshot := Snapshot{Code: card.ID, Title: card.Title, Description: card.Description, AcceptanceCriteria: card.Criteria, Status: card.Status}
	return tx.Create(&RequirementVersion{RequirementID: row.ID, Version: int64(card.Version), Snapshot: snapshot}).Error
}
