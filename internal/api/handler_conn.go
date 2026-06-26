package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/henkuoai/go-redis-man-web/internal/model"
)

// ListConnections 返回所有已保存的连接配置。
func (h *Handlers) ListConnections(c *gin.Context) {
	ok(c, h.store.ListConnections())
}

// CreateConnection 新建连接配置。
func (h *Handlers) CreateConnection(c *gin.Context) {
	var req model.SaveConnectionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	now := time.Now()
	conn := model.Connection{
		ID:        newID(),
		Name:      req.Name,
		Addr:      req.Addr,
		Username:  req.Username,
		Password:  req.Password,
		DB:        req.DB,
		TLS:       req.TLS,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := h.store.AddConnection(conn); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	ok(c, conn)
}

// UpdateConnection 更新连接配置。
func (h *Handlers) UpdateConnection(c *gin.Context) {
	id := c.Param("id")
	var req model.SaveConnectionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "参数无效: "+err.Error())
		return
	}
	exist, found := h.store.GetConnection(id)
	if !found {
		fail(c, http.StatusNotFound, "连接不存在")
		return
	}
	exist.Name = req.Name
	exist.Addr = req.Addr
	exist.Username = req.Username
	exist.Password = req.Password
	exist.DB = req.DB
	exist.TLS = req.TLS
	if err := h.store.UpdateConnection(exist); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	// 配置变更后移除旧客户端,下次激活时重建
	h.manager.Remove(id)
	ok(c, exist)
}

// DeleteConnection 删除连接配置及其客户端。
func (h *Handlers) DeleteConnection(c *gin.Context) {
	id := c.Param("id")
	if err := h.store.DeleteConnection(id); err != nil {
		fail(c, http.StatusNotFound, err.Error())
		return
	}
	h.manager.Remove(id)
	ok(c, nil)
}

// TestConnection 仅测试连通性,不激活。
func (h *Handlers) TestConnection(c *gin.Context) {
	id := c.Param("id")
	conn, found := h.store.GetConnection(id)
	if !found {
		fail(c, http.StatusNotFound, "连接不存在")
		return
	}
	if err := h.manager.TestConnection(conn); err != nil {
		fail(c, http.StatusBadRequest, "连接失败: "+err.Error())
		return
	}
	ok(c, gin.H{"ok": true})
}

// ActivateConnection 激活连接。
func (h *Handlers) ActivateConnection(c *gin.Context) {
	id := c.Param("id")
	conn, found := h.store.GetConnection(id)
	if !found {
		fail(c, http.StatusNotFound, "连接不存在")
		return
	}
	if err := h.manager.Activate(conn); err != nil {
		fail(c, http.StatusBadRequest, "激活失败: "+err.Error())
		return
	}
	ok(c, gin.H{"id": conn.ID, "name": conn.Name, "db": conn.DB})
}

// ActiveInfo 返回当前激活连接概要,未激活时 data 为 null。
func (h *Handlers) ActiveInfo(c *gin.Context) {
	conn, ok := h.manager.ActiveConn()
	if !ok {
		c.JSON(http.StatusOK, model.OK(nil))
		return
	}
	c.JSON(http.StatusOK, model.OK(gin.H{
		"id":   conn.ID,
		"name": conn.Name,
		"db":   conn.DB,
		"addr": conn.Addr,
	}))
}

// newID 生成 16 位十六进制 ID。
func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// atoi 安全解析整数。
func atoi(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
