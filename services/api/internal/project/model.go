package project

import (
	"encoding/json"
	"time"
)

type Card struct {
	Delivery    string   `json:"delivery,omitempty"`
	Passed      int      `json:"passed,omitempty"`
	ID          string   `json:"id"`
	Version     int      `json:"version"`
	Status      string   `json:"status"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Criteria    []string `json:"acceptanceCriteria"`
}

type Finding struct {
	Source   string `json:"sourceId"`
	Version  int    `json:"sourceVersion"`
	Kind     string `json:"kind"`
	Quote    string `json:"quote"`
	Reason   string `json:"reason"`
	Question string `json:"questionId,omitempty"`
	Decision string `json:"decision,omitempty"`
	Reviewer string `json:"reviewer,omitempty"`
	After    string `json:"after"`
}

type Change struct {
	ID     string `json:"resourceId"`
	Base   int    `json:"baseVersion"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type Group struct {
	ID      string   `json:"id"`
	Version int      `json:"version"`
	Status  string   `json:"status"`
	Blocked []string `json:"blockedBy"`
	Changes []Change `json:"changes"`
}

type Revalidation struct {
	By      string `json:"by"`
	At      string `json:"at"`
	From    int64  `json:"from"`
	To      int64  `json:"to"`
	Checked int    `json:"checked"`
	Reused  int    `json:"reused"`
	Version int    `json:"version"`
}

type Assignment struct {
	By string    `json:"by"`
	To string    `json:"to"`
	At time.Time `json:"at"`
}

type Report struct {
	Reviewer          string         `json:"reviewer,omitempty"`
	Assignments       []Assignment   `json:"assignments,omitempty"`
	RetireReason      string         `json:"retireReason,omitempty"`
	PauseReason       string         `json:"pauseReason,omitempty"`
	Attempts          int            `json:"attempts,omitempty"`
	RetryAt           *time.Time     `json:"retryAt,omitempty"`
	TriggeredBy       string         `json:"triggeredBy,omitempty"`
	BatchID           string         `json:"batchId,omitempty"`
	GroupID           string         `json:"groupId,omitempty"`
	Prerequisites     []string       `json:"prerequisites,omitempty"`
	Revalidations     []Revalidation `json:"revalidations,omitempty"`
	CheckedRevision   int64          `json:"checkedRevision,omitempty"`
	SubmittedBy       string         `json:"submittedBy,omitempty"`
	SubmittedAt       string         `json:"submittedAt,omitempty"`
	ReusedSources     int            `json:"reusedSources"`
	CheckedSources    int            `json:"checkedSources"`
	PreviousReport    string         `json:"previousReport,omitempty"`
	KnowledgeRevision int64          `json:"knowledgeRevision"`
	ReturnedAt        string         `json:"returnedAt,omitempty"`
	ReturnedBy        string         `json:"returnedBy,omitempty"`
	ReturnReason      string         `json:"returnReason,omitempty"`
	Error             string         `json:"error,omitempty"`
	ID                string         `json:"id"`
	Requirement       string         `json:"requirementId"`
	Base              int            `json:"baseVersion"`
	Version           int            `json:"version"`
	Status            string         `json:"status"`
	Proposal          string         `json:"proposedDescription"`
	Findings          []Finding      `json:"findings"`
	Groups            []Group        `json:"groups"`
	Answer            string         `json:"answer,omitempty"`
	Approved          string         `json:"approvedAt,omitempty"`
	ApprovedBy        string         `json:"approvedBy,omitempty"`
}

type Task struct {
	IssueURL      string  `json:"issueUrl"`
	IssueState    string  `json:"issueState"`
	Iteration     string  `json:"iteration"`
	TargetRelease string  `json:"targetRelease"`
	DependsOn     []int64 `json:"dependsOn" gorm:"serializer:json"`
	Planned       bool    `json:"planned"`
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	Code          string  `json:"code"`
	SourceVersion int     `json:"sourceVersion"`
	Status        string  `json:"status"`
	Assignee      string  `json:"assignee"`
	Priority      string  `json:"priority"`
	DueDate       string  `json:"dueDate"`
	Version       int     `json:"version"`
}

type Document struct {
	FormatVersion int             `json:"formatVersion"`
	Content       json.RawMessage `json:"content,omitempty" gorm:"type:jsonb"`
	Visibility    string          `json:"visibility"`
	Manage        bool            `json:"manage"`
	Readers       []string        `json:"readers" gorm:"serializer:json"`
	ID            int64           `json:"id"`
	Title         string          `json:"title"`
	Body          string          `json:"body"`
	Version       int             `json:"version"`
}

type Project struct {
	Internal          bool            `json:"internal"`
	TeamMember        bool            `json:"teamMember"`
	Inherited         bool            `json:"inherited"`
	VisibilityVersion int64           `json:"visibilityVersion"`
	Name              string          `json:"name"`
	Workspace         string          `json:"workspace"`
	WorkspaceName     string          `json:"workspaceName"`
	Documents         []Document      `json:"documents"`
	Email             string          `json:"email"`
	Role              string          `json:"role"`
	Cards             map[string]Card `json:"requirements"`
	History           []Card          `json:"history"`
	Reports           []*Report       `json:"reports"`
	Tasks             []Task          `json:"tasks"`
	Members           []string        `json:"members"`
	DecisionCodes     []string        `json:"decisionCodes"`
}

// 只用于识别预置的邀请示例、首次认领和测试夹具。
const ID = "00000000-0000-0000-0000-000000000001"
