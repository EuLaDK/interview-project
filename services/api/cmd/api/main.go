package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"time"

	"traceplan/api/internal/analysis"
	"traceplan/api/internal/approval"
	"traceplan/api/internal/auth"
	"traceplan/api/internal/document"
	"traceplan/api/internal/github"
	"traceplan/api/internal/knowledge"
	"traceplan/api/internal/middleware"
	"traceplan/api/internal/permission"
	"traceplan/api/internal/platform/config"
	"traceplan/api/internal/platform/database"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
	"traceplan/api/internal/requirement"
	"traceplan/api/internal/task"
	"traceplan/api/internal/workspace"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func routes(db *gorm.DB) *gin.Engine {
	return routesWithTransport(db, nil)
}

func routesWithTransport(db *gorm.DB, transport http.RoundTripper) *gin.Engine {
	// 只记录路由模板，避免把旧客户端 URL 中的搜索词、资源编号写入日志。
	router := gin.New()
	router.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Printf("%s %s %d %s", c.Request.Method, c.FullPath(), c.Writer.Status(), time.Since(start))
	}, gin.Recovery())
	router.GET("/health", func(ctx *gin.Context) {
		var count int64
		if !httpapi.DatabaseError(ctx, db.WithContext(ctx.Request.Context()).Table("app.projects").Count(&count).Error) {
			ctx.JSON(200, gin.H{"ok": true, "projects": count})
		}
	})
	auth.Register(router, db, transport)
	github.RegisterWebhook(router, db)
	router.GET("/api/v1/inbox", middleware.Session(db), workspace.Inbox(db))
	router.PUT("/api/v1/inbox", middleware.Session(db), workspace.Inbox(db))
	workspace.RegisterTeams(router.Group("/api/v1/workspaces", middleware.Session(db)), db)
	workspace.RegisterKeys(router.Group("/api/v1/model-keys", middleware.Session(db)), db)
	directory := router.Group("/api/v1/projects", middleware.Session(db))
	project.Register(directory, db)
	api := directory.Group("/:project")
	api.GET("/model-usage", workspace.ModelUsage(db))
	api.GET("/model-usage/calls", workspace.ModelCalls(db))
	api.PUT("/model-usage/budget", workspace.SaveBudget(db))
	permission.Register(api, db)
	requirement.Register(api, db)
	analysis.Register(api, db)
	approval.Register(api, db)
	task.Register(api, db)
	document.Register(api, db)
	knowledge.Register(api, db)
	github.Register(api, db)
	github.RegisterIssueSync(api, db, transport)
	api.GET("", func(ctx *gin.Context) {
		var data project.Project
		data.Email = ctx.GetString("email")
		// 可重复读保证各次查询看到同一时刻的数据，避免页面混用发布前后的版本。
		err := db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Raw("SELECT role,inherited FROM app.project_access WHERE project_id=? AND user_id=?", project.Current(tx), ctx.GetString("userID")).Row().Scan(&data.Role, &data.Inherited); err != nil {
				return err
			}
			var err error
			if data.Cards, err = requirement.Cards(tx); err != nil {
				return err
			}
			if err = requirement.Delivery(tx, data.Cards); err != nil {
				return err
			}
			if data.History, err = requirement.History(tx); err != nil {
				return err
			}
			if data.Reports, err = analysis.List(tx); err != nil {
				return err
			}
			// 只返回已公开决策对应的需求编号，卡片按需跳到决策记录。
			if err := tx.Raw("SELECT code FROM app.interview_decisions WHERE project_id=? ORDER BY code", project.Current(tx)).Scan(&data.DecisionCodes).Error; err != nil {
				return err
			}
			if data.Tasks, err = task.List(tx); err != nil {
				return err
			}
			if data.Documents, err = document.List(tx, ctx.GetString("userID")); err != nil {
				return err
			}
			var metadata struct {
				Name, Workspace, WorkspaceName string
				Internal, TeamMember           bool
				VisibilityVersion              int64
			}
			if err := tx.Raw(`SELECT p.name,'W-'||w.number AS workspace,w.name AS workspace_name,p.internal_visible AS internal,p.visibility_version,
			 EXISTS(SELECT 1 FROM app.workspace_members m WHERE m.workspace_id=w.id AND m.user_id=?) AS team_member
			 FROM app.projects p JOIN app.workspaces w ON p.workspace_id=w.id WHERE p.id=?`, ctx.GetString("userID"), project.Current(tx)).Scan(&metadata).Error; err != nil {
				return err
			}
			data.Name, data.Workspace, data.WorkspaceName = metadata.Name, metadata.Workspace, metadata.WorkspaceName
			data.Internal, data.TeamMember, data.VisibilityVersion = metadata.Internal, metadata.TeamMember, metadata.VisibilityVersion
			return tx.Raw(`SELECT u.email FROM app.users u JOIN app.project_members m ON u.id=m.user_id WHERE m.project_id=? AND m.role<>'Viewer' ORDER BY email`, project.Current(tx)).Scan(&data.Members).Error
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err == sql.ErrNoRows {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "当前账号暂无项目权限")
			return
		}
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(200, data)
		}
	})
	return router
}

func main() {
	db, err := database.NewPostgres(context.Background(), config.DatabaseURL())
	if err != nil {
		log.Fatal("连接数据库失败，请检查 DATABASE_URL 和 PostgreSQL 服务")
	}
	go analysis.Work(context.Background(), db)
	go requirement.IndexWorker(context.Background(), db)
	// 本机开发只监听回环地址，不向局域网开放数据库操作接口。
	server := http.Server{Addr: "127.0.0.1:8080", Handler: routes(db), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 1 << 20}
	log.Fatal(server.ListenAndServe())
}
