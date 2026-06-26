package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	redisops "github.com/henkuoai/go-redis-man-web/internal/redis"
)

// SlowLog 返回 Redis 慢日志。
func (h *Handlers) SlowLog(c *gin.Context) {
	cli, _ := h.manager.ActiveClient()
	count := int64(atoi(c.DefaultQuery("count", "128"), 128))
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	items, err := redisops.SlowLog(ctx, cli, count)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, items)
}

// ResetSlowLog 清空 Redis 慢日志。
func (h *Handlers) ResetSlowLog(c *gin.Context) {
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	if err := redisops.ResetSlowLog(ctx, cli); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, nil)
}

// History 返回本地命令历史(最新在前)。
func (h *Handlers) History(c *gin.Context) {
	ok(c, h.store.ListHistory())
}

// ClearHistory 清空本地命令历史。
func (h *Handlers) ClearHistory(c *gin.Context) {
	if err := h.store.ClearHistory(); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, nil)
}
