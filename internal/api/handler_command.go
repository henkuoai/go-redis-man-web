package api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/henkuoai/go-redis-man-web/internal/model"
	redisops "github.com/henkuoai/go-redis-man-web/internal/redis"
)

// RunCommand 执行任意原始命令并记录到本地命令历史。
func (h *Handlers) RunCommand(c *gin.Context) {
	var req model.CommandReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	res, err := redisops.Do(ctx, cli, req.Command)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	// 记录命令历史
	if conn, ok := h.manager.ActiveConn(); ok {
		h.store.AddHistory(model.HistoryItem{
			Command:   req.Command,
			ConnName:  conn.Name,
			DB:        conn.DB,
			CreatedAt: time.Now(),
		})
	}
	ok(c, res)
}
