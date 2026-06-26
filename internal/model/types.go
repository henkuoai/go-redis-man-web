package model

import "time"

// 统一响应码
const (
	CodeOK  = 0
	CodeErr = 1
)

// Response 是所有 API 的统一返回结构。
type Response struct {
	Code int         `json:"code"`
	Msg  string      `json:"msg"`
	Data interface{} `json:"data,omitempty"`
}

func OK(data interface{}) Response {
	return Response{Code: CodeOK, Msg: "ok", Data: data}
}

func Err(msg string) Response {
	return Response{Code: CodeErr, Msg: msg}
}

// Connection 描述一个可复用的 Redis 连接配置。
type Connection struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Addr      string    `json:"addr"` // host:port
	Username  string    `json:"username,omitempty"`
	Password  string    `json:"password,omitempty"`
	DB        int       `json:"db"`
	TLS       bool      `json:"tls"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SaveConnectionReq 用于新建/更新连接。
type SaveConnectionReq struct {
	Name     string `json:"name" binding:"required"`
	Addr     string `json:"addr" binding:"required"`
	Username string `json:"username"`
	Password string `json:"password"`
	DB       int    `json:"db"`
	TLS      bool   `json:"tls"`
}

// KeyItem 是键列表中的一行。
type KeyItem struct {
	Key  string `json:"key"`
	Type string `json:"type"` // string/list/hash/set/zset/stream/none
	TTL  int64  `json:"ttl"`  // 秒:-1 无过期,-2 不存在
	Size int64  `json:"size"` // 元素数量(string 为字节长度)
}

// ScanResult 是 SCAN 一页的结果。
type ScanResult struct {
	Cursor uint64    `json:"cursor"`
	Keys   []KeyItem `json:"keys"`
}

// KeyValue 是某个键的完整内容。
type KeyValue struct {
	Key   string      `json:"key"`
	Type  string      `json:"type"`
	TTL   int64       `json:"ttl"`
	Size  int64       `json:"size"`
	Value interface{} `json:"value"`
}

// CreateKeyReq 用于创建新键。
type CreateKeyReq struct {
	Key   string      `json:"key" binding:"required"`
	Type  string      `json:"type" binding:"required"`
	Value interface{} `json:"value"`
	TTL   int64       `json:"ttl"` // 秒,0 表示不过期
}

// SetTTLReq 设置过期时间。
type SetTTLReq struct {
	TTL int64 `json:"ttl"` // 秒,0/负数表示删除过期
}

// RenameReq 重命名键。
type RenameReq struct {
	NewKey string `json:"newKey" binding:"required"`
}

// MemberReq 用于对集合类键增删成员。
// Type 由服务端探测后填充,前端无需传。
type MemberReq struct {
	Type  string  `json:"type"`
	Dir   string  `json:"dir"`   // list: "left"|"right",默认 right
	Field string  `json:"field"` // hash 字段
	Score float64 `json:"score"` // zset 分数
	Value string  `json:"value"`
}

// CommandReq 执行原始命令。
type CommandReq struct {
	Command string `json:"command" binding:"required"`
}

// CommandResult 是原始命令的执行结果。
type CommandResult struct {
	Type   string      `json:"type"`   // status/string/integer/array/nil/error
	Result interface{} `json:"result"` // 已尽量转为可 JSON 序列化的值
}

// SlowlogItem 对应一条慢日志。
type SlowlogItem struct {
	ID         int64     `json:"id"`
	Time       time.Time `json:"time"`
	Duration   int64     `json:"duration"` // 微秒
	Args       []string  `json:"args"`
	ClientAddr string    `json:"clientAddr"`
	ClientName string    `json:"clientName"`
}

// HistoryItem 是通过本工具执行过的命令历史(本地存储)。
type HistoryItem struct {
	ID        int64     `json:"id"`
	Command   string    `json:"command"`
	ConnName  string    `json:"connName"`
	DB        int       `json:"db"`
	CreatedAt time.Time `json:"createdAt"`
}
