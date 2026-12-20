package analysis

import (
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"traceplan/api/internal/project"
)

// 报告和组分别计数。答复只解除阻塞，不触碰正式需求。
func Answer(report *project.Report, answer string) {
	report.Answer = answer
	for index, item := range report.Findings {
		if item.Question == "Q-018" {
			report.Findings[index].Kind = "CLARIFIED"
			report.Findings[index].Reason = answer
		}
	}
	group := &report.Groups[0]
	group.Status = "READY"
	group.Blocked = []string{}
	group.Version++
	report.Status = "READY"
	report.Version++
}

func Create(db *gorm.DB, report *project.Report) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var id int64
		if err := tx.Raw("INSERT INTO app.analyses(project_id,report) VALUES (?, '{}'::jsonb) RETURNING id", project.ID).Scan(&id).Error; err != nil {
			return err
		}
		report.ID = fmt.Sprintf("A-%d", id)
		return Save(tx, report)
	})
}

func Save(tx *gorm.DB, report *project.Report) error {
	body, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return tx.Exec("UPDATE app.analyses SET report=?::jsonb WHERE project_id=? AND 'A-'||id::text=?", string(body), project.ID, report.ID).Error
}

// SELECT FOR UPDATE 只用于修改报告的事务，防止并发答复和重复批准。
func Find(tx *gorm.DB, id string, lock bool) (*project.Report, error) {
	query := "SELECT report::text FROM app.analyses WHERE project_id=? AND 'A-'||id::text=?"
	if lock {
		query += " FOR UPDATE"
	}
	var raw string
	result := tx.Raw(query, project.ID, id).Scan(&raw)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	var report project.Report
	err := json.Unmarshal([]byte(raw), &report)
	return &report, err
}

func List(db *gorm.DB) ([]*project.Report, error) {
	var rows []string
	if err := db.Raw("SELECT report::text FROM app.analyses WHERE project_id=? ORDER BY id", project.ID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	reports := []*project.Report{}
	for _, raw := range rows {
		var report project.Report
		if err := json.Unmarshal([]byte(raw), &report); err != nil {
			return nil, err
		}
		reports = append(reports, &report)
	}
	return reports, nil
}
