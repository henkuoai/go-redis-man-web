package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/henkuoai/go-redis-man-web/internal/model"
	redisops "github.com/henkuoai/go-redis-man-web/internal/redis"
)

// ScanKeys 分页扫描键。
func (h *Handlers) ScanKeys(c *gin.Context) {
	cli, _ := h.manager.ActiveClient()
	cursor, _ := strconv.ParseUint(c.DefaultQuery("cursor", "0"), 10, 64)
	match := c.DefaultQuery("match", "*")
	count := int64(atoi(c.DefaultQuery("count", "100"), 100))
	keyType := c.Query("type")

	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	res, err := redisops.ScanKeys(ctx, cli, cursor, match, count, keyType)
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, res)
}

// GetKey 读取单个键的完整内容。
func (h *Handlers) GetKey(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		fail(c, http.StatusBadRequest, "缺少 key 参数")
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	kv, err := redisops.GetValue(ctx, cli, key)
	if err != nil {
		if errors.Is(err, redisops.ErrKeyNotFound) {
			fail(c, http.StatusNotFound, "键不存在")
			return
		}
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, kv)
}

// CreateKey 创建新键。
func (h *Handlers) CreateKey(c *gin.Context) {
	var req model.CreateKeyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	if err := redisops.CreateKey(ctx, cli, req); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	ok(c, gin.H{"key": req.Key})
}

// DeleteKey 删除键。
func (h *Handlers) DeleteKey(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		fail(c, http.StatusBadRequest, "缺少 key 参数")
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	if err := redisops.DeleteKey(ctx, cli, key); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, nil)
}

// SetTTL 设置键的过期时间。
func (h *Handlers) SetTTL(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		fail(c, http.StatusBadRequest, "缺少 key 参数")
		return
	}
	var req model.SetTTLReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	if err := redisops.SetTTL(ctx, cli, key, req.TTL); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, nil)
}

// RenameKey 重命名键。
func (h *Handlers) RenameKey(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		fail(c, http.StatusBadRequest, "缺少 key 参数")
		return
	}
	var req model.RenameReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	if err := redisops.RenameKey(ctx, cli, key, req.NewKey); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	ok(c, gin.H{"newKey": req.NewKey})
}

// AddMember 向集合类键添加成员(类型由服务端探测)。
func (h *Handlers) AddMember(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		fail(c, http.StatusBadRequest, "缺少 key 参数")
		return
	}
	var req model.MemberReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	typ, err := cli.Type(ctx, key).Result()
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	req.Type = typ
	if err := redisops.AddMember(ctx, cli, key, req); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	ok(c, nil)
}

// RemoveMember 从集合类键移除成员(类型由服务端探测)。
func (h *Handlers) RemoveMember(c *gin.Context) {
	key := c.Query("key")
	if key == "" {
		fail(c, http.StatusBadRequest, "缺少 key 参数")
		return
	}
	var req model.MemberReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	cli, _ := h.manager.ActiveClient()
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()
	typ, err := cli.Type(ctx, key).Result()
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	req.Type = typ
	if err := redisops.RemoveMember(ctx, cli, key, req); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	ok(c, nil)
}
