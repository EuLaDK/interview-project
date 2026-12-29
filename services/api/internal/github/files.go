package github

import (
	"context"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type pullFile struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

func (g *issueClient) pullFiles(db *gorm.DB, bound func(*gin.Context) bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != "Owner" || !bound(c) || g.token == "" {
			httpapi.Fail(c, 403, "DISABLED", "需要项目负责人权限和独立的 PR 读取授权")
			return
		}
		num := c.Param("number")
		page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
		base, head := c.Query("base"), c.Query("head")
		if err != nil || page < 1 || page > 100 || (page > 1 && (base == "" || head == "")) {
			httpapi.Fail(c, 400, "INVALID", "请从第一页读取 PR 提交信息")
			return
		}
		link := "https://github.com/" + g.name + "/pull/" + num
		if !pullLink.MatchString(link) {
			httpapi.Fail(c, 400, "INVALID", "请核对 PR 编号")
			return
		}
		conn := db.WithContext(c.Request.Context())
		authorized := func() bool {
			var allowed bool
			err := conn.Raw(`SELECT EXISTS(SELECT 1 FROM app.acceptance_events e JOIN app.requirements r ON r.id=e.requirement_id
      JOIN app.project_members m ON m.project_id=r.project_id AND m.role='Owner' AND m.user_id=?
      WHERE r.project_id=? AND lower(e.pull_url)=lower(?))`, c.GetString("userID"), project.Current(conn), link).Scan(&allowed).Error
			if httpapi.DatabaseError(c, err) {
				return false
			}
			if !allowed {
				httpapi.Fail(c, 404, "NOT_FOUND", "找不到已关联的 PR")
			}
			return allowed
		}
		if !authorized() {
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		type pull struct {
			Number  int64
			Changed int `json:"changed_files"`
			Base    struct {
				Repo struct{ ID int64 }
				SHA  string
			}
			Head struct{ SHA string }
		}
		path := "/pulls/" + num
		var before, after pull
		var files []pullFile
		if g.request(ctx, "GET", path, "", &before) != nil || before.Base.Repo.ID != g.repository || strconv.FormatInt(before.Number, 10) != num || before.Head.SHA == "" || before.Base.SHA == "" {
			httpapi.Fail(c, 502, "UNAVAILABLE", "无法核对 PR，请检查仓库和读取权限")
			return
		}
		if (head != "" && head != before.Head.SHA) || (base != "" && base != before.Base.SHA) {
			httpapi.Fail(c, 409, "CHANGED", "提交已变化，请重新查看第一页")
			return
		}
		if g.request(ctx, "GET", path+"/files?per_page=30&page="+strconv.Itoa(page), "", &files) != nil || files == nil || len(files) > 30 ||
			g.request(ctx, "GET", path, "", &after) != nil || after != before {
			httpapi.Fail(c, 502, "UNAVAILABLE", "无法核对 PR，可能已更新或读取授权失效")
			return
		}
		for i := range files {
			file := &files[i]
			if len(file.Patch) > 8192 {
				file.Patch = file.Patch[:8192]
				for !utf8.ValidString(file.Patch) {
					file.Patch = file.Patch[:len(file.Patch)-1]
				}
				file.Truncated = true
			}
		}
		if authorized() {
			c.JSON(200, gin.H{"head": before.Head.SHA, "base": before.Base.SHA, "page": page, "total": before.Changed, "items": files})
		}
	}
}
