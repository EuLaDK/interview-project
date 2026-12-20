package requirement

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/project"
)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	handle := func(ctx *gin.Context) {
		conn := db.WithContext(ctx.Request.Context())
		cards, err := Cards(conn)
		if httpapi.DatabaseError(ctx, err) {
			return
		}
		id := ctx.Param("id")
		if id != "" && cards[id].ID == "" {
			httpapi.Fail(ctx, 404, "NOT_FOUND", "找不到需求")
			return
		}
		if ctx.Request.Method == "GET" {
			ctx.JSON(200, cards[id])
			return
		}
		if id == "" {
			var number int
			if httpapi.DatabaseError(ctx, conn.Raw("SELECT nextval('app.draft_code')").Scan(&number).Error) {
				return
			}
			ctx.Set("draftCode", fmt.Sprintf("REQ-%03d", number))
		}
		card := Draft(ctx, &project.Project{Cards: cards})
		if ctx.IsAborted() {
			return
		}
		err = conn.Transaction(func(tx *gorm.DB) error { return Save(tx, card) })
		if errors.Is(err, ErrConflict) {
			httpapi.Conflict(ctx, card.Version)
			return
		}
		if !httpapi.DatabaseError(ctx, err) {
			ctx.JSON(ctx.Writer.Status(), card)
		}
	}
	api.POST("/requirements", handle)
	api.GET("/requirements/:id", handle)
	api.PATCH("/requirements/:id", handle)
}
