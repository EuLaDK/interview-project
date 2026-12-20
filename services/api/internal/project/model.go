package project

type Card struct {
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

type Report struct {
	Error       string    `json:"error,omitempty"`
	ID          string    `json:"id"`
	Requirement string    `json:"requirementId"`
	Base        int       `json:"baseVersion"`
	Version     int       `json:"version"`
	Status      string    `json:"status"`
	Proposal    string    `json:"proposedDescription"`
	Findings    []Finding `json:"findings"`
	Groups      []Group   `json:"groups"`
	Answer      string    `json:"answer,omitempty"`
	Approved    string    `json:"approvedAt,omitempty"`
	ApprovedBy  string    `json:"approvedBy,omitempty"`
}

type Task struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Code          string `json:"code"`
	SourceVersion int    `json:"sourceVersion"`
	Status        string `json:"status"`
	Assignee      string `json:"assignee"`
	Priority      string `json:"priority"`
	DueDate       string `json:"dueDate"`
	Version       int    `json:"version"`
}

type Document struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Version int    `json:"version"`
}

type Project struct {
	Documents []Document      `json:"documents"`
	Email     string          `json:"email"`
	Role      string          `json:"role"`
	Cards     map[string]Card `json:"requirements"`
	History   []Card          `json:"history"`
	Reports   []*Report       `json:"reports"`
	Tasks     []Task          `json:"tasks"`
	Members   []string        `json:"members"`
}

// 本地演示仅开放 P-1，公开编号与数据库 UUID 分开。
const ID = "00000000-0000-0000-0000-000000000001"
