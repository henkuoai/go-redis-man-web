# go-redis-man-web

一个用 Go + Gin 编写的 Redis 客户端管理工具,单二进制、本地运行,内置 Web 界面。

前端使用 Tailwind CSS + Alpine.js(CDN 引入),由 Gin 托管为静态资源,通过 `/api` 接口与后端交互。

## 功能

- **多连接管理**:保存多个 Redis 连接配置(名称/地址/用户名/密码/DB/TLS),持久化到本地,可随时切换
- **仪表盘**:Redis 版本、运行时长、内存、客户端数、角色、键数量、Keyspace 等指标卡片 + INFO 摘要
- **键浏览与编辑**:
  - SCAN 分页浏览(支持通配匹配、按类型过滤)
  - 完整支持 `string` / `list` / `hash` / `set` / `zset` 五种类型的增删改查
  - `stream` 类型只读浏览
  - 键的创建、删除、重命名、TTL 设置
  - 集合类成员的添加与删除
- **控制台**:执行任意原始 Redis 命令(支持引号/转义解析),危险命令(FLUSHDB/FLUSHALL)前端二次确认
- **日志**:
  - Redis 慢日志(SLOWLOG)查看与清空
  - 本工具执行过的命令历史(本地持久化,上限 500 条,可清空)
- **数据库切换**:在 DB 0-15 间切换

## 界面预览

> 截图均为本工具实际运行界面。左侧为连接管理栏,顶部为功能标签(仪表盘 / Keys / 控制台 / 日志)。

### 1. 仪表盘 — Redis 状态总览

展示版本、运行时长、内存、客户端连接数、角色、键数量等指标卡片,以及 INFO 摘要。

![仪表盘](web/static/screenshots/1.png)

### 2. Keys — 键浏览与编辑

左侧键列表(SCAN 分页,带类型/大小/TTL),右侧键详情区按类型展示并可编辑(string 可改值,hash/set/zset/list 可增删成员)。

![Keys 浏览与编辑](web/static/screenshots/2.png)

### 3. 控制台 — 原始命令执行

直接输入任意 Redis 命令执行,结果按类型(状态/字符串/整数/数组)格式化展示;危险命令(FLUSHDB/FLUSHALL)会二次确认,↑↓ 键切换历史。

![控制台](web/static/screenshots/3.png)

### 4. 日志 — 慢日志与命令历史

左侧 Redis 慢日志(命令、耗时μs、时间),右侧本工具执行过的命令历史(可点击重跑),各自支持清空。

![日志](web/static/screenshots/4.png)

## 快速开始

### 构建

需要 Go 1.21+:

```bash
go build -o redisman-web .
```

### 运行

```bash
./redisman-web
```

默认监听 `127.0.0.1:8080`,浏览器打开 http://127.0.0.1:8080 即可。

### 命令行参数

| 参数       | 默认值          | 说明                           |
| ---------- | --------------- | ------------------------------ |
| `-addr`    | `127.0.0.1:8080` | 监听地址                       |
| `-data`    | `./data`        | 数据目录(连接配置与命令历史) |
| `-static`  | `./web/static`  | 静态前端目录                   |
| `-debug`   | `false`         | 开启 Gin 调试日志              |

示例:

```bash
./redisman-web -addr 0.0.0.0:8080 -data /var/lib/redisman
```

## 项目结构

```
.
├── main.go                      # 入口:flag 解析、初始化、启动
├── internal/
│   ├── config/config.go         # 连接配置与命令历史的 JSON 持久化
│   ├── model/types.go           # 请求/响应结构体、统一响应封装
│   ├── redis/
│   │   ├── manager.go           # 多连接客户端管理、激活态、DB 切换
│   │   └── operations.go        # SCAN/各类型读写/INFO/SlowLog/原始命令
│   └── api/
│       ├── router.go            # 路由注册、静态托管、活跃连接中间件
│       ├── handler_conn.go      # 连接 CRUD/测试/激活
│       ├── handler_info.go      # INFO/Stats/DBSize/切库
│       ├── handler_key.go       # 键扫描/读写/TTL/rename/成员增删
│       ├── handler_command.go   # 原始命令控制台
│       └── handler_log.go       # 慢日志/命令历史
├── web/static/
│   ├── index.html               # 单页骨架(Tailwind/Alpine CDN)
│   └── app.js                   # Alpine 组件:状态、视图、API 封装
└── data/                        # 运行时生成(connections.json / history.json)
```

## API 概览

所有接口前缀 `/api`,统一返回 `{code, msg, data}`。

| 方法     | 路径                         | 说明                       |
| -------- | ---------------------------- | -------------------------- |
| GET/POST | `/connections`               | 列出/新建连接              |
| PUT/DELETE | `/connections/:id`         | 更新/删除连接              |
| POST     | `/connections/:id/test`      | 测试连通性(不激活)        |
| POST     | `/connections/:id/activate`  | 激活连接                   |
| GET      | `/active`                    | 当前激活连接概要           |
| GET      | `/info`                      | 原始 INFO 文本与分段       |
| GET      | `/stats`                     | 仪表盘指标                 |
| GET      | `/dbsize`                    | 当前库键数量               |
| POST     | `/db/:index`                 | 切换数据库                 |
| GET      | `/keys`                      | SCAN 扫描键(支持 match/type) |
| POST     | `/keys`                      | 创建键                     |
| GET      | `/key?key=`                  | 读取键完整内容             |
| DELETE   | `/key?key=`                  | 删除键                     |
| POST     | `/key/ttl?key=`              | 设置 TTL                   |
| POST     | `/key/rename?key=`           | 重命名                     |
| POST     | `/key/member?key=`           | 添加成员                   |
| DELETE   | `/key/member?key=`           | 删除成员                   |
| POST     | `/command`                   | 执行原始命令               |
| GET/DELETE | `/slowlog`                 | 慢日志查看/清空            |
| GET/DELETE | `/history`                 | 命令历史查看/清空          |

## 安全说明

- 本工具**默认仅监听 `127.0.0.1`**,设计为本地开发使用,**无鉴权**。
- 连接密码以**明文**存储在 `data/connections.json`。
- 若需供团队/公网使用,请通过 `-addr` 谨慎设置监听地址,并自行放在反向代理(带鉴权)之后;不建议直接暴露。
- 控制台可执行任意命令(包括 `FLUSHALL`),前端对危险命令有二次确认,但仍请谨慎操作。

## 技术备注

- 使用 `SCAN` 而非 `KEYS` 浏览键,避免阻塞大库;默认每页 count 100。
- 前端 Tailwind/Alpine 经 CDN 引入,需运行环境能访问公网;如需离线或生产使用,可将 CDN 资源下载到 `web/static` 本地引用,或切换到 Tailwind 独立 CLI 构建。
- TLS 连接默认跳过证书校验,便于连接自签名实例。
