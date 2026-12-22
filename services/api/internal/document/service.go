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

// 列表、图谱和编辑入口使用同一条可见性规则。管理员也不能绕过私人范围。
const fromMembers = ` FROM app.documents d JOIN app.project_members m ON m.project_id=d.project_id
 WHERE d.project_id=? AND `
const permitted = ` AND (
 d.visibility='PROJECT' OR (d.visibility='MANAGERS' AND m.role IN ('Owner','Admin'))
 OR (d.visibility IN ('PRIVATE','SELECTED') AND d.author_id=m.user_id)
 OR (d.visibility='SELECTED' AND EXISTS(SELECT 1 FROM app.document_readers r
 WHERE r.project_id=d.project_id AND r.document_id=d.id AND r.user_id=m.user_id)))`

const visible = fromMembers + "m.user_id=?" + permitted

// 用同一可见性谓词求受众交集。只有每位参与者都命中时，才取回一次文档正文。
func Common(db *gorm.DB, participants []string) ([]project.Document, error) {
	docs := []project.Document{}
	err := db.Raw(`SELECT d.id,d.title,d.body,d.version,d.visibility`+fromMembers+"m.user_id IN ?"+permitted+
		" GROUP BY d.project_id,d.id HAVING count(*)=? ORDER BY d.id", project.Current(db), participants, len(participants)).Scan(&docs).Error
	return docs, err
}

const manages = `(d.author_id=m.user_id OR (d.author_id IS NULL AND m.role='Owner'))`

func List(db *gorm.DB, uid string) ([]project.Document, error) {
	documents := []project.Document{}
	err := db.Raw(`SELECT d.id,d.title,d.body,d.version,d.visibility,COALESCE(`+manages+`,false) AS manage,
 CASE WHEN `+manages+` THEN COALESCE((SELECT json_agg(u.email ORDER BY u.email)
 FROM app.document_readers r JOIN app.users u ON u.id=r.user_id
 WHERE r.project_id=d.project_id AND r.document_id=d.id),'[]') ELSE '[]' END AS readers`+visible+" ORDER BY d.id", project.Current(db), uid).Scan(&documents).Error
	return documents, err
}

func Register(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("/documents/:id/versions", func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id < 1 {
			httpapi.Fail(c, 404, "NOT_FOUND", "文档不可见或不存在")
			return
		}
		conn := db.WithContext(c.Request.Context())
		type revision struct {
			Title   string `json:"title"`
			Body    string `json:"body"`
			Version int    `json:"version"`
		}
		items := []revision{}
		// 同时检查当前授权与历史受众。后来公开的文档不能带出原来的私人版本。
		err = conn.Raw(`WITH allowed AS (SELECT d.project_id,d.id,m.user_id,m.role`+visible+` AND d.id=?)
 SELECT v.title,v.body,v.version FROM app.document_versions v JOIN allowed a ON v.project_id=a.project_id AND v.document_id=a.id
 WHERE v.visibility='PROJECT' OR (v.visibility='MANAGERS' AND a.role IN ('Owner','Admin'))
 OR (v.visibility IN ('PRIVATE','SELECTED') AND v.author_id=a.user_id)
 OR (v.visibility='SELECTED' AND a.user_id=ANY(v.readers))
 ORDER BY v.version DESC`, project.Current(conn), c.GetString("userID"), id).Scan(&items).Error
		if httpapi.DatabaseError(c, err) {
			return
		}
		if len(items) == 0 {
			httpapi.Fail(c, 404, "NOT_FOUND", "文档不可见或不存在")
			return
		}
		c.JSON(200, items)
	})
	save := func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Title, Body     string
			ExpectedVersion int
			Visibility      string
			Readers         []string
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
		creating := ctx.Param("id") == ""
		if !creating {
			var err error
			id, err = strconv.ParseInt(ctx.Param("id"), 10, 64)
			if err != nil || id <= 0 || input.ExpectedVersion < 1 {
				httpapi.Fail(ctx, 400, "INVALID", "文档编号或版本无效")
				return
			}
		}
		pid, uid := project.Current(conn), ctx.GetString("userID")
		snapshot := func(tx *gorm.DB) error {
			// 必须在名单更新完成后追加；快照写入失败时一并回滚文档与授权。
			return tx.Exec("INSERT INTO app.document_versions SELECT * FROM app.document_snapshot WHERE project_id=? AND document_id=?", pid, id).Error
		}
		fail := func(status int, message string) error {
			httpapi.Fail(ctx, status, "DOCUMENT_ACCESS", message)
			return gorm.ErrInvalidData
		}
		err := conn.Transaction(func(tx *gorm.DB) error {
			var role string
			if err := tx.Raw("SELECT role FROM app.project_members WHERE project_id=? AND user_id=? FOR SHARE", pid, uid).Scan(&role).Error; err != nil {
				return err
			}
			if role == "" || role == "Viewer" {
				return fail(403, "无权编辑文档")
			}
			if !creating {
				var old struct {
					Version    int
					Visibility string
					Manage     bool
				}
				result := tx.Raw("SELECT d.version,d.visibility,COALESCE("+manages+",false) AS manage"+visible+" AND d.id=? FOR UPDATE OF d", pid, uid, id).Scan(&old)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return fail(404, "文档不可见或不存在")
				}
				if !old.Manage && (old.Visibility == "SELECTED" || input.Visibility != "" || input.Readers != nil) {
					return fail(403, "无权修改该文档或公开范围")
				}
				if input.ExpectedVersion != old.Version {
					httpapi.Fail(ctx, 409, "VERSION_CONFLICT", "文档已更新，请对照当前内容修改")
					return gorm.ErrInvalidData
				}
				if input.Visibility == "" && input.Readers == nil {
					if err := tx.Exec("UPDATE app.documents SET title=?,body=?,version=version+1 WHERE project_id=? AND id=?", input.Title, input.Body, pid, id).Error; err != nil {
						return err
					}
					return snapshot(tx)
				}
			} else if input.Visibility == "" {
				input.Visibility = "PROJECT"
			}
			switch input.Visibility {
			case "MANAGERS":
				if role != "Admin" && role != "Owner" {
					return fail(403, "仅项目管理者可设置该范围")
				}
			case "PROJECT", "PRIVATE", "SELECTED":
			default:
				return fail(400, "文档范围无效")
			}
			if (input.Visibility == "SELECTED") != (len(input.Readers) > 0) {
				return fail(400, "请核对指定成员")
			}
			if creating {
				if err := tx.Raw("INSERT INTO app.documents(project_id,title,body,author_id,visibility) VALUES (?,?,?,?,?) RETURNING id", pid, input.Title, input.Body, uid, input.Visibility).Scan(&id).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Exec("UPDATE app.documents SET title=?,body=?,visibility=?,author_id=COALESCE(author_id,?),version=version+1 WHERE project_id=? AND id=?", input.Title, input.Body, input.Visibility, uid, pid, id).Error; err != nil {
					return err
				}
				if err := tx.Exec("DELETE FROM app.document_readers WHERE project_id=? AND document_id=?", pid, id).Error; err != nil {
					return err
				}
			}
			// 所有指定成员必须仍在当前项目。数量不符时整个事务回滚，避免半份授权。
			if len(input.Readers) > 0 {
				for i, email := range input.Readers {
					input.Readers[i] = strings.ToLower(strings.TrimSpace(email))
				}
				result := tx.Exec(`INSERT INTO app.document_readers(project_id,document_id,user_id)
 SELECT m.project_id,?,m.user_id FROM app.project_members m JOIN app.users u ON m.user_id=u.id
 WHERE m.project_id=? AND m.user_id<>? AND u.email IN ?`, id, pid, uid, input.Readers)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != int64(len(input.Readers)) {
					return fail(400, "指定成员无效或重复")
				}
			}
			return snapshot(tx)
		})
		if ctx.IsAborted() || httpapi.DatabaseError(ctx, err) {
			return
		}
		status := 200
		if creating {
			status = 201
		}
		ctx.JSON(status, gin.H{"id": id})
	}
	api.POST("/documents", save)
	api.PATCH("/documents/:id", save)
}
