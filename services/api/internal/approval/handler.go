package approval

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"traceplan/api/internal/platform/httpapi"
	"traceplan/api/internal/requirement"
)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	decide := func(ctx *gin.Context, reject bool) {
		input, ok := httpapi.Bind[struct {
			ExpectedVersion int
			Reason          string
		}](ctx)
		if !ok {
			return
		}
		key := ctx.GetHeader("Idempotency-Key")
		if (reject && !httpapi.Valid(input.Reason, 2000)) || (!reject && input.Reason != "") {
			httpapi.Fail(ctx, 400, "INVALID", "请检查审批操作与退回理由")
			return
		}
		if !httpapi.Valid(key, 128) || input.ExpectedVersion < 1 {
			httpapi.Fail(ctx, 400, "INVALID", "请提供审批请求编号和版本")
			return
		}
		var receipt json.RawMessage
		err := db.WithContext(ctx.Request.Context()).Transaction(func(tx *gorm.DB) error {
			var err error
			receipt, err = Decide(tx, ctx.Param("report"), ctx.Param("group"), key, input.ExpectedVersion, ctx.GetString("userID"), input.Reason)
			return err
		})
		switch err {
		case nil:
			ctx.JSON(200, receipt)
		case gorm.ErrRecordNotFound:
			httpapi.Fail(ctx, 404, "NOT_FOUND", "分析不存在")
		case requirement.ErrConflict:
			httpapi.Fail(ctx, 409, "PLAN_STALE", "需求已变化，请重新核对变更")
		case ErrBlocked:
			httpapi.Fail(ctx, 409, "NOT_READY", "执行组无法批准")
		case ErrPermission:
			httpapi.Fail(ctx, 403, "FORBIDDEN", "审批权限已变更")
		case ErrKey:
			httpapi.Fail(ctx, 409, "KEY_REUSED", "审批编号已使用")
		default:
			httpapi.DatabaseError(ctx, err)
		}
	}
	api.POST("/analyses/:report/groups/:group/approve", func(ctx *gin.Context) { decide(ctx, false) })
	api.POST("/analyses/:report/groups/:group/reject", func(ctx *gin.Context) { decide(ctx, true) })
}
