package document

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

var reference = regexp.MustCompile(`\[(REQ-[0-9]+)\]`)

func List(db *gorm.DB) ([]project.Document, error) {
	documents := []project.Document{}
	err := db.Table("app.documents").Where("project_id=?", project.Current(db)).Order("id").Find(&documents).Error
	return documents, err
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
	save := func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Title, Body     string
			ExpectedVersion int
		}](ctx)
		if !ok {
			return
		}
		input.Title = strings.TrimSpace(input.Title)
		if !httpapi.Valid(input.Title, 160) || !httpapi.Valid(input.Body, 50000) {
			httpapi.Fail(ctx, 400, "INVALID", "请检查标题和文档正文")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		// 引用编号来自用户输入，集中查一次数据库，避免逐个查询或引用外部项目的内容。
		codes := map[string]bool{}
		for _, match := range reference.FindAllStringSubmatch(input.Body, -1) {
			codes[match[1]] = true
		}
		if len(codes) > 0 {
			ids := make([]string, 0, len(codes))
			for code := range codes {
				ids = append(ids, code)
			}
			var count int64
			if httpapi.DatabaseError(ctx, conn.Table("app.requirements").Where("project_id=? AND code IN ?", project.Current(conn), ids).Count(&count).Error) {
				return
			}
			if count != int64(len(ids)) {
				httpapi.Fail(ctx, 400, "INVALID_REFERENCE", "文档引用了不存在的需求")
				return
			}
		}
		var id int64
		if ctx.Param("id") == "" {
			err := conn.Raw("INSERT INTO app.documents(project_id,title,body) VALUES (?,?,?) RETURNING id", project.Current(conn), input.Title, input.Body).Scan(&id).Error
			if !httpapi.DatabaseError(ctx, err) {
				ctx.JSON(201, gin.H{"id": id})
			}
			return
		}
		id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
		if err != nil || id <= 0 || input.ExpectedVersion < 1 {
			httpapi.Fail(ctx, 400, "INVALID", "文档编号或版本无效")
			return
		}
		result := conn.Exec("UPDATE app.documents SET title=?,body=?,version=version+1 WHERE project_id=? AND id=? AND version=?", input.Title, input.Body, project.Current(conn), id, input.ExpectedVersion)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected == 0 {
			httpapi.Fail(ctx, 409, "VERSION_CONFLICT", "文档已更新，请对照当前内容修改")
			return
		}
		ctx.JSON(200, gin.H{"id": id})
	}
	api.POST("/documents", save)
	api.PATCH("/documents/:id", save)
}
