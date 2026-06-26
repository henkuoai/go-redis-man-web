// Package config 负责把连接配置与命令历史持久化到本地 JSON 文件。
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/henkuoai/go-redis-man-web/internal/model"
)

// maxHistory 是本地命令历史保留的上限(环形)。
const maxHistory = 500

// Store 在内存中持有连接配置与命令历史,并落盘到 data 目录。
type Store struct {
	mu      sync.RWMutex
	dir     string
	conns   []model.Connection
	history []model.HistoryItem
	histSeq int64
}

// New 创建 Store,若目录不存在则创建,并加载已有数据。
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) connPath() string { return filepath.Join(s.dir, "connections.json") }
func (s *Store) histPath() string { return filepath.Join(s.dir, "history.json") }

func (s *Store) load() error {
	if b, err := os.ReadFile(s.connPath()); err == nil {
		if err := json.Unmarshal(b, &s.conns); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if b, err := os.ReadFile(s.histPath()); err == nil {
		if err := json.Unmarshal(b, &s.history); err != nil {
			return err
		}
		for _, h := range s.history {
			if h.ID > s.histSeq {
				s.histSeq = h.ID
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Store) saveConns() error {
	b, err := json.MarshalIndent(s.conns, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.connPath(), b, 0o600)
}

func (s *Store) saveHistory() error {
	b, err := json.MarshalIndent(s.history, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.histPath(), b, 0o600)
}

// ListConnections 返回所有连接配置的副本。
func (s *Store) ListConnections() []model.Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Connection, len(s.conns))
	copy(out, s.conns)
	return out
}

// GetConnection 按 ID 查找连接。
func (s *Store) GetConnection(id string) (model.Connection, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.conns {
		if c.ID == id {
			return c, true
		}
	}
	return model.Connection{}, false
}

// AddConnection 新增连接。
func (s *Store) AddConnection(c model.Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns = append(s.conns, c)
	return s.saveConns()
}

// UpdateConnection 更新连接,保留创建时间。
func (s *Store) UpdateConnection(c model.Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.conns {
		if s.conns[i].ID == c.ID {
			c.CreatedAt = s.conns[i].CreatedAt
			c.UpdatedAt = time.Now()
			s.conns[i] = c
			return s.saveConns()
		}
	}
	return errors.New("connection not found")
}

// DeleteConnection 删除连接。
func (s *Store) DeleteConnection(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.conns {
		if c.ID == id {
			s.conns = append(s.conns[:i], s.conns[i+1:]...)
			return s.saveConns()
		}
	}
	return errors.New("connection not found")
}

// AddHistory 追加一条命令历史,超出上限时丢弃最早的。
func (s *Store) AddHistory(h model.HistoryItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.histSeq++
	h.ID = s.histSeq
	if h.CreatedAt.IsZero() {
		h.CreatedAt = time.Now()
	}
	s.history = append(s.history, h)
	if len(s.history) > maxHistory {
		s.history = s.history[len(s.history)-maxHistory:]
	}
	_ = s.saveHistory()
}

// ListHistory 返回命令历史,最新在前。
func (s *Store) ListHistory() []model.HistoryItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.HistoryItem, len(s.history))
	copy(out, s.history)
	// 倒序,最新在前
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// ClearHistory 清空命令历史。
func (s *Store) ClearHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = nil
	s.histSeq = 0
	return s.saveHistory()
}
