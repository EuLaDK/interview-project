package document

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

type comment struct {
	ID        int64           `json:"id"`
	Author    string          `json:"author"`
	Start     int             `json:"start"`
	Quote     string          `json:"quote"`
	Message   string          `json:"message"`
	CreatedAt time.Time       `json:"createdAt"`
	Revision  int64           `json:"revision"`
	Resolved  bool            `json:"resolved"`
	Events    json.RawMessage `json:"events" gorm:"type:jsonb"`
}

func registerComments(api *gin.RouterGroup, db *gorm.DB) {
	api.GET("/documents/:id/comments", func(ctx *gin.Context) {
		id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
		version, versionErr := strconv.Atoi(ctx.Query("version"))
		if err != nil || id < 1 || versionErr != nil || version < 1 {
			httpapi.Fail(ctx, 400, "INVALID", "请指定文档和版本")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		items := []comment{}
		// 可见性与文档历史共用。文档后来公开时，原先私人版本中的讨论仍只对原受众开放。
		err = conn.Raw(`WITH allowed AS (SELECT d.project_id,d.id,m.user_id,m.role,m.inherited`+visible+` AND d.id=?),
          readable AS (SELECT v.project_id,v.document_id,v.version`+visibleVersions+` AND v.version=?)
          SELECT c.id,u.email AS author,c.start_offset AS start,c.quote,c.message,c.created_at,c.revision,c.resolved,
            coalesce((SELECT jsonb_agg(jsonb_build_object('revision',e.revision,'action',e.action,
              'author',a.email,'message',e.message,'createdAt',e.created_at) ORDER BY e.revision)
              FROM app.comment_events e JOIN app.users a ON a.id=e.author_id WHERE e.comment_id=c.id),'[]') AS events
          FROM readable v JOIN app.document_comments c USING(project_id,document_id,version)
          JOIN app.users u ON u.id=c.author_id ORDER BY c.id`, project.Current(conn), ctx.GetString("userID"), id, version).Scan(&items).Error
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, items)
		}
	})
	api.POST("/documents/:id/comments/:comment/events", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Version, ExpectedRevision int64
			Action, Message           string
		}](ctx)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
		commentID, commentErr := strconv.ParseInt(ctx.Param("comment"), 10, 64)
		input.Message = strings.TrimSpace(input.Message)
		reply := input.Action == "REPLY" && httpapi.Valid(input.Message, 2000)
		toggle := (input.Action == "RESOLVE" || input.Action == "REOPEN") && input.Message == ""
		if err != nil || commentErr != nil || id < 1 || commentID < 1 || input.Version < 1 || input.ExpectedRevision < 1 || (!reply && !toggle) {
			httpapi.Fail(ctx, 400, "INVALID", "请核对批注操作，回复需填写 1 至 2000 字")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		// 一次更新只追加一个事件。文档改版、批注被处理或撤权都不能覆盖别人的决定。
		result := conn.Exec(`WITH source AS (SELECT d.project_id,d.id,d.version,m.user_id`+writeVisible+`
              AND m.role<>'Viewer' AND d.id=? AND d.version=? FOR SHARE OF m,d),
          changed AS (
            UPDATE app.document_comments c SET revision=c.revision+1,resolved=?
            FROM source s WHERE c.project_id=s.project_id AND c.document_id=s.id AND c.version=s.version
              AND c.id=? AND c.revision=? AND c.resolved=?
            RETURNING c.id,c.revision,s.user_id
          )
          INSERT INTO app.comment_events(comment_id,revision,author_id,action,message)
          SELECT id,revision,user_id,?,? FROM changed`, project.Current(conn), ctx.GetString("userID"), id, input.Version,
			input.Action == "RESOLVE", commentID, input.ExpectedRevision, input.Action == "REOPEN", input.Action, input.Message)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(ctx, 409, "COMMENT_CHANGED", "批注、文档版本或权限已变化，请重新核对")
			return
		}
		ctx.JSON(201, gin.H{"revision": input.ExpectedRevision + 1})
	})
	api.POST("/documents/:id/comments", func(ctx *gin.Context) {
		input, ok := httpapi.Bind[struct {
			Version        int
			Start          *int
			Quote, Message string
		}](ctx)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(ctx.Param("id"), 10, 64)
		if err != nil || id < 1 || input.Version < 1 || input.Start == nil || *input.Start < 0 || *input.Start >= 50000 || !httpapi.Valid(input.Quote, 1000) || !httpapi.Valid(input.Message, 2000) {
			httpapi.Fail(ctx, 400, "INVALID", "请选择 1 至 1000 字原文，并填写不超过 2000 字的批注")
			return
		}
		conn := db.WithContext(ctx.Request.Context())
		// PostgreSQL 的 substring 按字符且从 1 开始计数，Web 传入的是从 0 开始的 Unicode 码点位置。
		// 单条语句锁定成员和文档后再写入，避免权限或正文在核对与保存之间变化。
		var commentID int64
		result := conn.Raw(`WITH source AS (SELECT d.project_id,d.id,d.version,d.body,m.user_id`+writeVisible+`
              AND m.role<>'Viewer' AND d.id=? AND d.version=? FOR SHARE OF m,d)
          INSERT INTO app.document_comments(project_id,document_id,version,author_id,start_offset,quote,message)
          SELECT project_id,id,version,user_id,?,?,? FROM source WHERE substring(body FROM ? FOR length(?::text))=?
          RETURNING id`, project.Current(conn), ctx.GetString("userID"), id, input.Version, *input.Start, input.Quote, strings.TrimSpace(input.Message), *input.Start+1, input.Quote, input.Quote).Scan(&commentID)
		if httpapi.DatabaseError(ctx, result.Error) {
			return
		}
		if result.RowsAffected != 1 {
			httpapi.Fail(ctx, 409, "COMMENT_CHANGED", "原文、版本或权限已变化，请重新核对选区")
			return
		}
		ctx.JSON(201, gin.H{"id": commentID})
	})
}
