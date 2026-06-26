package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	redisops "github.com/henkuoai/go-redis-man-web/internal/redis"
)

// Info 返回原始 INFO 文本与分段解析。
func (h *Handlers) Info(c *gin.Context) {
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	raw, err := redisops.Info(ctx, cli)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, gin.H{"raw": raw, "sections": redisops.ParseInfo(raw)})
}

// Stats 返回仪表盘指标。
func (h *Handlers) Stats(c *gin.Context) {
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	stats, err := redisops.Stats(ctx, cli)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, stats)
}

// DBSize 返回当前库键数量。
func (h *Handlers) DBSize(c *gin.Context) {
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	n, err := redisops.DBSize(ctx, cli)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, gin.H{"dbSize": n})
}

// SwitchDB 切换当前活跃连接的数据库。
func (h *Handlers) SwitchDB(c *gin.Context) {
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 {
		fail(c, http.StatusBadRequest, "无效的数据库索引")
		return
	}
	if err := h.manager.SwitchDB(index); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	ok(c, gin.H{"db": index})
}
