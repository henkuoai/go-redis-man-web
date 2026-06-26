// Package api 实现 go-redis-man-web 的 HTTP 接口与静态资源托管。
package api

import (
	"net/http"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/henkuoai/go-redis-man-web/internal/config"
	"github.com/henkuoai/go-redis-man-web/internal/model"
	"github.com/henkuoai/go-redis-man-web/internal/redis"
)

// requestTimeout 是单次 Redis 请求的超时。
const requestTimeout = 10 * time.Second

// Handlers 持有所有依赖,供路由方法使用。
type Handlers struct {
	store   *config.Store
	manager *redis.Manager
}

// NewHandlers 构造 Handlers。
func NewHandlers(store *config.Store, manager *redis.Manager) *Handlers {
	return &Handlers{store: store, manager: manager}
}

// Register 注册路由并托管静态前端。
func (h *Handlers) Register(r *gin.Engine, staticDir string) {
	api := r.Group("/api")
	{
		// 连接管理(无需活跃连接)
		conn := api.Group("/connections")
		{
			conn.GET("", h.ListConnections)
			conn.POST("", h.CreateConnection)
			conn.PUT("/:id", h.UpdateConnection)
			conn.DELETE("/:id", h.DeleteConnection)
			conn.POST("/:id/test", h.TestConnection)
			conn.POST("/:id/activate", h.ActivateConnection)
		}
		api.GET("/active", h.ActiveInfo)

		// 以下接口需要已激活的连接
		data := api.Group("")
		data.Use(h.requireActive())
		{
			data.GET("/info", h.Info)
			data.GET("/stats", h.Stats)
			data.GET("/dbsize", h.DBSize)
			data.POST("/db/:index", h.SwitchDB)

			data.GET("/keys", h.ScanKeys)
			data.POST("/keys", h.CreateKey)

			data.GET("/key", h.GetKey)
			data.DELETE("/key", h.DeleteKey)
			data.POST("/key/ttl", h.SetTTL)
			data.POST("/key/rename", h.RenameKey)
			data.POST("/key/member", h.AddMember)
			data.DELETE("/key/member", h.RemoveMember)

			data.POST("/command", h.RunCommand)

			data.GET("/slowlog", h.SlowLog)
			data.DELETE("/slowlog", h.ResetSlowLog)
			data.GET("/history", h.History)
			data.DELETE("/history", h.ClearHistory)
		}
	}

	// 静态前端
	if staticDir != "" {
		indexFile := filepath.Join(staticDir, "index.html")
		r.GET("/", func(c *gin.Context) {
			c.File(indexFile)
		})
		r.Static("/static", staticDir)
		// 其它路径回退到首页(SPA 友好)
		r.NoRoute(func(c *gin.Context) {
			c.File(indexFile)
		})
	}
}

// requireActive 确保数据接口存在已激活的 Redis 连接。
func (h *Handlers) requireActive() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, err := h.manager.ActiveClient(); err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, model.Err("尚未激活连接,请先在左侧连接一个 Redis"))
			return
		}
		c.Next()
	}
}

// ok 输出成功响应。
func ok(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, model.OK(data))
}

// fail 输出失败响应。
func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, model.Err(msg))
}
