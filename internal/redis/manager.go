// Package redis 封装 go-redis 客户端:多连接管理、激活态切换与各类键操作。
package redis

import (
	"context"
	"crypto/tls"
	"errors"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/henkuoai/go-redis-man-web/internal/model"
)

// ErrNoActiveConn 表示尚未激活任何连接。
var ErrNoActiveConn = errors.New("no active connection, please activate one first")

// Manager 维护多个 Redis 连接的客户端,并跟踪当前激活的连接。
type Manager struct {
	mu       sync.RWMutex
	clients  map[string]goredis.UniversalClient
	activeID string
	active   *model.Connection
}

// NewManager 创建连接管理器。
func NewManager() *Manager {
	return &Manager{clients: make(map[string]goredis.UniversalClient)}
}

// build 根据连接配置创建客户端。
func build(c model.Connection) goredis.UniversalClient {
	opts := &goredis.Options{
		Addr:         c.Addr,
		Username:     c.Username,
		Password:     c.Password,
		DB:           c.DB,
		MaxRetries:   3,
		MinIdleConns: 2,
	}
	if c.TLS {
		// 本地工具,默认不校验证书,便于连接自签名 TLS 实例。
		opts.TLSConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return goredis.NewClient(opts)
}

// Activate 建立连接并执行 PING,成功后设为当前活跃连接。
// 已存在的旧客户端会被关闭后按最新配置重建。
func (m *Manager) Activate(c model.Connection) error {
	cli := build(c)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		_ = cli.Close()
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.clients[c.ID]; ok {
		_ = old.Close()
	}
	m.clients[c.ID] = cli
	cc := c
	m.activeID = c.ID
	m.active = &cc
	return nil
}

// SwitchDB 切换当前活跃连接的数据库(通过重建客户端实现)。
func (m *Manager) SwitchDB(db int) error {
	m.mu.Lock()
	active := m.active
	id := m.activeID
	m.mu.Unlock()
	if active == nil {
		return ErrNoActiveConn
	}

	nc := *active
	nc.DB = db
	cli := build(nc)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		_ = cli.Close()
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.clients[id]; ok {
		_ = old.Close()
	}
	m.clients[id] = cli
	m.active.DB = db
	return nil
}

// TestConnection 仅测试连通性,不改变激活态。
func (m *Manager) TestConnection(c model.Connection) error {
	cli := build(c)
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return cli.Ping(ctx).Err()
}

// Remove 关闭并移除某个连接的客户端;若它是当前激活连接则清空激活态。
func (m *Manager) Remove(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cli, ok := m.clients[id]; ok {
		_ = cli.Close()
		delete(m.clients, id)
	}
	if m.activeID == id {
		m.activeID = ""
		m.active = nil
	}
}

// ActiveClient 返回当前激活连接的客户端。
func (m *Manager) ActiveClient() (goredis.UniversalClient, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.activeID == "" {
		return nil, ErrNoActiveConn
	}
	cli, ok := m.clients[m.activeID]
	if !ok {
		return nil, ErrNoActiveConn
	}
	return cli, nil
}

// ActiveConn 返回当前激活连接的配置副本。
func (m *Manager) ActiveConn() (model.Connection, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.active == nil {
		return model.Connection{}, false
	}
	return *m.active, true
}

// Close 关闭所有客户端。
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, cli := range m.clients {
		_ = cli.Close()
	}
	m.clients = make(map[string]goredis.UniversalClient)
	m.activeID = ""
	m.active = nil
}
