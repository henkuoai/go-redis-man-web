package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/henkuoai/go-redis-man-web/internal/model"
)

// ErrKeyNotFound 表示键不存在。
var ErrKeyNotFound = errors.New("key not found")

// ScanKeys 执行一页 SCAN,并为每个键补全类型/TTL/大小。
// keyType 非空时使用 SCAN TYPE 在服务端按类型过滤。
func ScanKeys(ctx context.Context, cli goredis.UniversalClient, cursor uint64, match string, count int64, keyType string) (model.ScanResult, error) {
	var keys []string
	var next uint64
	var err error
	if keyType != "" {
		keys, next, err = cli.ScanType(ctx, cursor, match, count, keyType).Result()
	} else {
		keys, next, err = cli.Scan(ctx, cursor, match, count).Result()
	}
	if err != nil {
		return model.ScanResult{}, err
	}
	result := model.ScanResult{Cursor: next, Keys: []model.KeyItem{}}
	if len(keys) == 0 {
		return result, nil
	}

	// 第一轮管线:取类型与 TTL
	pipe := cli.Pipeline()
	typeCmds := make([]*goredis.StatusCmd, len(keys))
	ttlCmds := make([]*goredis.DurationCmd, len(keys))
	for i, k := range keys {
		typeCmds[i] = pipe.Type(ctx, k)
		ttlCmds[i] = pipe.TTL(ctx, k)
	}
	if _, err := pipe.Exec(ctx); err != nil && !isNilErr(err) {
		return result, err
	}

	// 第二轮管线:按已知类型补大小
	pipe = cli.Pipeline()
	sizeCmds := make([]*goredis.IntCmd, len(keys))
	for i, k := range keys {
		sizeCmds[i] = keySizeCmd(ctx, pipe, k, typeCmds[i].Val())
	}
	_, _ = pipe.Exec(ctx)

	for i, k := range keys {
		typ := typeCmds[i].Val()
		if typ == "none" {
			continue // 已过期
		}
		result.Keys = append(result.Keys, model.KeyItem{
			Key:  k,
			Type: typ,
			TTL:  ttlSeconds(ttlCmds[i].Val()),
			Size: sizeCmds[i].Val(),
		})
	}
	return result, nil
}

// keySizeCmd 按类型返回计算大小的管线命令;未知类型返回恒为 0 的占位命令。
func keySizeCmd(ctx context.Context, pipe goredis.Pipeliner, key, typ string) *goredis.IntCmd {
	switch typ {
	case "string":
		return pipe.StrLen(ctx, key)
	case "list":
		return pipe.LLen(ctx, key)
	case "hash":
		return pipe.HLen(ctx, key)
	case "set":
		return pipe.SCard(ctx, key)
	case "zset":
		return pipe.ZCard(ctx, key)
	case "stream":
		return pipe.XLen(ctx, key)
	}
	cmd := goredis.NewIntCmd(ctx, "GET", key) // 占位,执行后忽略结果
	_ = pipe.Process(ctx, cmd)
	return cmd
}

// ttlSeconds 把 go-redis 的 TTL Duration 折算为秒级语义。
func ttlSeconds(d time.Duration) int64 {
	switch d {
	case -1 * time.Nanosecond:
		return -1 // 永不过期
	case -2 * time.Nanosecond:
		return -2 // 键不存在
	default:
		return int64(d.Seconds())
	}
}

// GetValue 读取一个键的类型、TTL、大小与值。
func GetValue(ctx context.Context, cli goredis.UniversalClient, key string) (model.KeyValue, error) {
	typ, err := cli.Type(ctx, key).Result()
	if err != nil {
		return model.KeyValue{}, err
	}
	if typ == "none" {
		return model.KeyValue{}, ErrKeyNotFound
	}
	ttl := ttlSeconds(cli.TTL(ctx, key).Val())

	kv := model.KeyValue{Key: key, Type: typ, TTL: ttl}
	switch typ {
	case "string":
		kv.Value, err = cli.Get(ctx, key).Result()
		kv.Size = cli.StrLen(ctx, key).Val()
	case "list":
		kv.Value, err = cli.LRange(ctx, key, 0, -1).Result()
		kv.Size = cli.LLen(ctx, key).Val()
	case "hash":
		kv.Value, err = cli.HGetAll(ctx, key).Result()
		kv.Size = cli.HLen(ctx, key).Val()
	case "set":
		kv.Value, err = cli.SMembers(ctx, key).Result()
		kv.Size = cli.SCard(ctx, key).Val()
	case "zset":
		zs, e := cli.ZRangeWithScores(ctx, key, 0, -1).Result()
		err = e
		kv.Size = cli.ZCard(ctx, key).Val()
		kv.Value = zToSlice(zs)
	case "stream":
		msgs, e := cli.XRange(ctx, key, "-", "+").Result()
		err = e
		kv.Size = cli.XLen(ctx, key).Val()
		kv.Value = xMsgToSlice(msgs)
	default:
		kv.Value = "(unsupported type: " + typ + ")"
	}
	if err != nil && !isNilErr(err) {
		return model.KeyValue{}, err
	}
	return kv, nil
}

func zToSlice(zs []goredis.Z) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(zs))
	for _, z := range zs {
		out = append(out, map[string]interface{}{
			"member": z.Member,
			"score":  z.Score,
		})
	}
	return out
}

func xMsgToSlice(msgs []goredis.XMessage) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, map[string]interface{}{
			"id":     m.ID,
			"values": m.Values,
		})
	}
	return out
}

// CreateKey 按类型创建键并可选设置 TTL。
func CreateKey(ctx context.Context, cli goredis.UniversalClient, req model.CreateKeyReq) error {
	switch req.Type {
	case "string":
		if err := cli.Set(ctx, req.Key, toString(req.Value), 0).Err(); err != nil {
			return err
		}
	case "list":
		vals := toStringSlice(req.Value)
		if len(vals) == 0 {
			return errors.New("list value must be a non-empty array")
		}
		if err := cli.RPush(ctx, req.Key, toAnySlice(vals)...).Err(); err != nil {
			return err
		}
	case "hash":
		m := toStringMap(req.Value)
		if len(m) == 0 {
			return errors.New("hash value must be a non-empty object")
		}
		if err := cli.HSet(ctx, req.Key, m).Err(); err != nil {
			return err
		}
	case "set":
		vals := toStringSlice(req.Value)
		if len(vals) == 0 {
			return errors.New("set value must be a non-empty array")
		}
		if err := cli.SAdd(ctx, req.Key, toAnySlice(vals)...).Err(); err != nil {
			return err
		}
	case "zset":
		zs, err := toZSlice(req.Value)
		if err != nil {
			return err
		}
		if len(zs) == 0 {
			return errors.New("zset value must be a non-empty array of {member,score}")
		}
		if err := cli.ZAdd(ctx, req.Key, zs...).Err(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported type for create: %s", req.Type)
	}

	if req.TTL > 0 {
		if err := cli.Expire(ctx, req.Key, time.Duration(req.TTL)*time.Second).Err(); err != nil {
			return err
		}
	}
	return nil
}

// SetTTL 设置键的过期时间;ttl<=0 表示移除过期。
func SetTTL(ctx context.Context, cli goredis.UniversalClient, key string, ttl int64) error {
	if ttl <= 0 {
		return cli.Persist(ctx, key).Err()
	}
	return cli.Expire(ctx, key, time.Duration(ttl)*time.Second).Err()
}

// RenameKey 重命名键。
func RenameKey(ctx context.Context, cli goredis.UniversalClient, key, newKey string) error {
	return cli.Rename(ctx, key, newKey).Err()
}

// DeleteKey 删除键。
func DeleteKey(ctx context.Context, cli goredis.UniversalClient, key string) error {
	return cli.Del(ctx, key).Err()
}

// AddMember 向集合类键添加成员。
func AddMember(ctx context.Context, cli goredis.UniversalClient, key string, req model.MemberReq) error {
	switch req.Type {
	case "list":
		if req.Value == "" {
			return errors.New("list member requires value")
		}
		if req.Dir == "left" {
			return cli.LPush(ctx, key, req.Value).Err()
		}
		return cli.RPush(ctx, key, req.Value).Err()
	case "hash":
		if req.Field == "" {
			return errors.New("hash member requires field")
		}
		return cli.HSet(ctx, key, req.Field, req.Value).Err()
	case "set":
		if req.Value == "" {
			return errors.New("set member requires value")
		}
		return cli.SAdd(ctx, key, req.Value).Err()
	case "zset":
		if req.Value == "" {
			return errors.New("zset member requires value")
		}
		return cli.ZAdd(ctx, key, goredis.Z{Score: req.Score, Member: req.Value}).Err()
	default:
		return fmt.Errorf("unsupported type for add member: %s", req.Type)
	}
}

// RemoveMember 从集合类键移除成员。
func RemoveMember(ctx context.Context, cli goredis.UniversalClient, key string, req model.MemberReq) error {
	switch req.Type {
	case "list":
		if req.Value == "" {
			return errors.New("list member requires value")
		}
		return cli.LRem(ctx, key, 0, req.Value).Err()
	case "hash":
		if req.Field == "" {
			return errors.New("hash member requires field")
		}
		return cli.HDel(ctx, key, req.Field).Err()
	case "set":
		if req.Value == "" {
			return errors.New("set member requires value")
		}
		return cli.SRem(ctx, key, req.Value).Err()
	case "zset":
		if req.Value == "" {
			return errors.New("zset member requires value")
		}
		return cli.ZRem(ctx, key, req.Value).Err()
	default:
		return fmt.Errorf("unsupported type for remove member: %s", req.Type)
	}
}

// Info 返回原始 INFO 文本。
func Info(ctx context.Context, cli goredis.UniversalClient) (string, error) {
	return cli.Info(ctx).Result()
}

// DBSize 返回当前库的键数量。
func DBSize(ctx context.Context, cli goredis.UniversalClient) (int64, error) {
	return cli.DBSize(ctx).Result()
}

// ParseInfo 把 INFO 文本解析为 section -> key -> value。
func ParseInfo(raw string) map[string]map[string]string {
	sections := map[string]map[string]string{}
	current := "server"
	sections[current] = map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			current = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "#")))
			if sections[current] == nil {
				sections[current] = map[string]string{}
			}
			continue
		}
		kv := strings.SplitN(line, ":", 2)
		if len(kv) != 2 {
			continue
		}
		sections[current][kv[0]] = kv[1]
	}
	return sections
}

// Stats 蒸馏出仪表盘需要的指标。
func Stats(ctx context.Context, cli goredis.UniversalClient) (map[string]interface{}, error) {
	raw, err := cli.Info(ctx).Result()
	if err != nil {
		return nil, err
	}
	sections := ParseInfo(raw)
	server := sections["server"]
	clients := sections["clients"]
	memory := sections["memory"]
	replication := sections["replication"]
	keyspace := sections["keyspace"]

	dbSize, _ := cli.DBSize(ctx).Result()

	stats := map[string]interface{}{
		"version":          server["redis_version"],
		"mode":             server["redis_mode"],
		"os":               server["os"],
		"uptimeSeconds":    parseIntSafe(server["uptime_in_seconds"]),
		"connectedClients": parseIntSafe(clients["connected_clients"]),
		"blockedClients":   parseIntSafe(clients["blocked_clients"]),
		"usedMemory":       memory["used_memory_human"],
		"usedMemoryPeak":   memory["used_memory_peak_human"],
		"maxMemory":        memory["maxmemory_human"],
		"memPolicy":        memory["maxmemory_policy"],
		"role":             replication["role"],
		"dbSize":           dbSize,
		"keyspace":         keyspace,
		"sections":         sections,
	}
	return stats, nil
}

// SlowLog 返回慢日志条目。
func SlowLog(ctx context.Context, cli goredis.UniversalClient, count int64) ([]model.SlowlogItem, error) {
	entries, err := cli.SlowLogGet(ctx, count).Result()
	if err != nil {
		return nil, err
	}
	out := make([]model.SlowlogItem, 0, len(entries))
	for _, e := range entries {
		out = append(out, model.SlowlogItem{
			ID:         e.ID,
			Time:       e.Time,
			Duration:   e.Duration.Microseconds(),
			Args:       e.Args,
			ClientAddr: e.ClientAddr,
			ClientName: e.ClientName,
		})
	}
	return out, nil
}

// ResetSlowLog 清空慢日志。
func ResetSlowLog(ctx context.Context, cli goredis.UniversalClient) error {
	return cli.SlowLogReset(ctx).Err()
}

// Do 执行任意原始命令并返回归一化结果。
func Do(ctx context.Context, cli goredis.UniversalClient, command string) (model.CommandResult, error) {
	args, err := parseCommand(command)
	if err != nil {
		return model.CommandResult{}, err
	}
	if len(args) == 0 {
		return model.CommandResult{}, errors.New("empty command")
	}
	val, err := cli.Do(ctx, toAnySlice(args)...).Result()
	if err != nil && !isNilErr(err) {
		return model.CommandResult{Type: "error", Result: err.Error()}, nil
	}
	norm := normalize(val)
	return model.CommandResult{Type: resultType(norm), Result: norm}, nil
}

// parseCommand 把一行命令按 shell 规则切分为参数(支持单/双引号与反斜杠转义)。
func parseCommand(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inSingle, inDouble := false, false
	flush := func() {
		if cur.Len() > 0 {
			args = append(args, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && !inSingle:
			i++
			cur.WriteByte(s[i])
		case c == '\'' && !inDouble:
			inSingle = !inSingle
		case c == '"' && !inSingle:
			inDouble = !inDouble
		case (c == ' ' || c == '\t') && !inSingle && !inDouble:
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	if inSingle || inDouble {
		return nil, errors.New("unterminated quote in command")
	}
	flush()
	return args, nil
}

func normalize(v interface{}) interface{} {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(x)
	case string:
		return x
	case int64:
		return x
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, e := range x {
			out[i] = normalize(e)
		}
		return out
	default:
		return fmt.Sprintf("%v", x)
	}
}

func resultType(v interface{}) string {
	switch v.(type) {
	case nil:
		return "nil"
	case string:
		return "string"
	case int64:
		return "integer"
	case []interface{}:
		return "array"
	default:
		return "string"
	}
}

// ---- 类型转换辅助 ----

func toString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func toStringSlice(v interface{}) []string {
	arr, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		out = append(out, toString(e))
	}
	return out
}

func toStringMap(v interface{}) map[string]interface{} {
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for k, val := range m {
		out[k] = toString(val)
	}
	return out
}

func toZSlice(v interface{}) ([]goredis.Z, error) {
	arr, ok := v.([]interface{})
	if !ok {
		return nil, errors.New("zset value must be an array")
	}
	zs := make([]goredis.Z, 0, len(arr))
	for _, e := range arr {
		m, ok := e.(map[string]interface{})
		if !ok {
			return nil, errors.New("zset entry must be {member,score}")
		}
		score := 0.0
		if s, ok := m["score"]; ok {
			switch x := s.(type) {
			case float64:
				score = x
			case string:
				score, _ = strconv.ParseFloat(x, 64)
			}
		}
		member := toString(m["member"])
		zs = append(zs, goredis.Z{Score: score, Member: member})
	}
	return zs, nil
}

func toAnySlice(vals []string) []interface{} {
	out := make([]interface{}, len(vals))
	for i, v := range vals {
		out[i] = v
	}
	return out
}

func parseIntSafe(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// isNilErr 判断 go-redis 的 redis.Nil(键不存在)。
func isNilErr(err error) bool {
	return errors.Is(err, goredis.Nil)
}
