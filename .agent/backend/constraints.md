# 07 · 后端约束（Go）

> 当写后端代码、加接口、改状态机、动合约/竞价/账务时遵循本文件。竞价引擎细则见 `backend/bidding-engine.md`，存储与中间件边界见 `backend/tech-stack.md`，通用原则见 `general/principles.md`。

## 0. 前提假设

| 项 | 假设 |
|---|---|
| 后端语言 | **Go 1.22.x**（`go.mod` 写 `go 1.22`；不升 1.23，for-range 语义变更会引入并发闭包取错值） |
| Web 框架 | Gin 1.10 + GORM 1.25 |
| 存储 | **MySQL 8.0**（业务真相源）+ **Redis 7.2**（原子计数/幂等/会话）+ **Kafka 3.7**（行为事件）+ **MinIO**（素材与资质） |
| 金额类型 | **`DECIMAL(18,4)`**，Go 侧 `shopspring/decimal`；**全程禁止 float** |
| 时间 | UTC 存储 + `DATETIME(3)`（毫秒精度，事件去重依赖） |
| 需求锚点 | `docs/` 需求分析 docx（37 FR / 16 BR / 15 AC）+ `docs/prototype/` 四份原型 |

## 1. 工程结构

```
cmd/
  api/            # HTTP 服务入口
  worker/         # Kafka 消费 + gocron 定时任务
  migrate/        # DDL 执行
  seed/           # 演示数据
internal/
  handler/        # 四端路由分组（admin / advertiser / media / open）
  service/        # 账户/投放/审核/合约/财务/报表 业务编排
  engine/         # 竞价引擎：matcher / ecpm / floor / winner / fallback（纯函数）
  model/          # GORM 模型 + 状态机 + 枚举常量
  store/          # MySQL / Redis / MinIO 访问
  event/          # Kafka 生产与消费
  middleware/     # JWT / RBAC / 限流 / request_id
pkg/              # money、idgen、decimalutil 等可复用工具
deploy/sql/       # schema.sql
web/{admin,advertiser,media,consumer}/
```

- 包名全小写、单数；文件名小写下划线；一个文件一个职责。
- **`internal/engine` 不依赖 `store`、不发网络请求、不读全局变量**——它是纯函数集合，这是能被单测覆盖的前提。
- 状态机逻辑集中在 `model` 一处，禁止业务代码里散落 `if status == "执行中"`。

## 2. 十二条编码铁律（违反即打回）

| # | 铁律 | 要求 | 反例（禁止） |
|---|---|---|---|
| **1** | 金额类型 | 一律 `DECIMAL(18,4)` + `shopspring/decimal`；DB 用 `DECIMAL` 列 | `amount float64`、`price float32` |
| **2** | 唯一索引兜底 | `consumption` 建 `UNIQUE(request_id, event_type)`；Redis 去重只是第一道 | 只靠 Redis SETNX |
| **3** | 合约计数原子 | 锁定计数与已交付计数一律 **Redis Lua 原子递增**，用返回值判断是否超量 | Go 里 `get → +1 → set` |
| **4** | 合约先于竞价 | 只有 `status=执行中` 且 `delivered < lock_count` 的合约进优先池；`待媒体确认` 一条流量都不占 | 建合约即进池、或竞价后才判断合约 |
| **5** | 幂等先于扣费 | 曝光/点击/转化**先按 `request_id + 事件类型` 去重**，再写流水；三条流各自独立键 | 收到事件直接写 `consumption` |
| **6** | 分账快照 | 扣费瞬间把当时的 `share_ratio` 写进流水；后续调比例不改历史账 | 结算时再查当前比例 |
| **7** | 底价取最大值 | 底价 = `max(平台底价, 广告位底价)`，两者都要参与 | 只比其中一个 |
| **8** | 审核重走全流程 | 驳回后修改重提必须回到「待机审」，不得沿用上次机审结论；**人工复核只作用于「待人工复核」态，不得从「待机审」直接判定** | 直接置为「已上线」；从待机审跳过机审走人工 |
| **9** | 平台不发起合约 | 管理端**不提供**创建合约接口，只有查看/暂停/恢复 | 管理端出现"新建合约" |
| **10** | 权限服务端判定 | 角色只从 JWT claim 读；**请求体/query 里的角色、user_id 一律忽略** | `if req.Role == "媒体"` |
| **11** | 结算单幂等 | `UNIQUE(media_id, period)`；定时任务重跑不产出第二张 | 只靠代码里 `if exists` 判断 |
| **12** | 流水只增不改 | 消费/充值/结算流水表**无 UPDATE、无 DELETE**；冲正用反向流水 | 改历史流水"抹平"差异 |

> 前端对应的"金额展示换算"与"越权渲染拦截"见 `frontend/code-style.md` / `frontend/permission.md`，后端这里是数据与接口的真相源。

## 3. 状态机

三套状态机，全部集中在 `model` 包，统一走 `Transition(from, to)` 守卫：

| 状态机 | 状态集合 | 合法迁移 | 备注 |
|---|---|---|---|
| **合约** | 待媒体确认 / 执行中 / 已暂停 / 已完成 / 已撤回 | 待媒体确认→执行中（媒体确认）<br>待媒体确认→已撤回（广告主撤回）<br>执行中→已暂停（平台暂停）<br>已暂停→执行中（平台恢复）<br>执行中→已完成（达量） | 终态：已完成、已撤回 |
| **创意审核** | 待机审 / 待人工复核 / 已上线 / 已拒绝 | 待机审→待人工复核（机审命中）<br>待机审→已上线（机审通过且无需人工）<br>待人工复核→已上线<br>待人工复核→已拒绝 | 已拒绝后修改重提 → 回到待机审 |
| **账户/媒体准入** | 待提交 / 待审核 / 正常 / 冻结 / 拒绝 | 待提交→待审核→正常/拒绝<br>正常↔冻结 | 冻结期间不可创建计划、不可接流量 |

- 非法迁移返回**明确错误**（`ErrIllegalTransition`），不许静默忽略。
- 每次状态变更写一条**变更记录/时间线**，含 `from`、`to`、操作人、原因、时间。

## 4. 并发

- 正确性靠 **Redis 原子操作 + DB 唯一索引/事务**，不靠应用层 `sync.Mutex` 猜。
- 合约计数用 Lua（见 `backend/tech-stack.md §2`），扣费去重用 `SETNX`，两者都**必须**以返回值判定成败。
- 演示并发（20 并发竞价、100 并发计数）用 goroutine + `sync.WaitGroup` 起压，断言最终值精确。
- 所有共享状态访问走 `store`，不得绕开。

## 5. 接口与错误码

| 场景 | HTTP | 业务码约定 |
|---|---|---|
| 未登录 / token 失效 | 401 | `UNAUTHORIZED` |
| 角色不匹配 | 403 | `FORBIDDEN`（**必须声明未做任何数据改动**） |
| 资源不存在或不属于当前用户 | 404 | `NOT_FOUND`（**不要用 403 暴露他人资源存在**） |
| 参数校验失败 | 400 | `INVALID_ARGUMENT` |
| 状态机非法迁移 | 409 | `ILLEGAL_TRANSITION` |
| 余额不足 / 合约超量 | 409 | `INSUFFICIENT_BALANCE` / `CONTRACT_EXHAUSTED` |
| 内部错误 | 500 | `INTERNAL`（不泄露堆栈给前端） |

- 统一响应结构：`{code, message, data, request_id}`。
- 每个请求生成 `request_id` 并透传到日志、Kafka 消息头、下游调用。

## 6. 命名 / 注释 / 日志

- 变量/函数见名知义；状态值用常量（`ContractRunning` 等），禁止魔法字符串。
- 公共函数写 Go doc；状态机迁移处必须注释"对应需求文档第几条规则"。
- 日志结构化（key=value），关键动作必须打印：动作、`request_id`、涉及 ID、前后状态、金额、淘汰原因。

## 7. 静态检查（提交前必过）

- `gofmt -l` 无输出 / `go vet ./...` 退出码 0 / `golangci-lint run` 无 error。
- 编译通过、单测通过（见 `general/acceptance.md`）。

## 8. 后端一页速查

1. 这次改动对应哪条 FR、哪条状态机迁移？——答不上来就不做。
2. 金额是 `DECIMAL` 吗？有没有 `float64` 混进来？
3. 合约计数是 Lua 原子递增吗？合约是否先于竞价？
4. 去重键含 `request_id` **和** 事件类型吗？分账比例快照了吗？
5. 权限是从 JWT claim 读的吗？平台有没有多出"发起合约"的口子？
6. 流水是只增不改吗？结算单有唯一约束吗？
7. 新增 Go 包是否至少携带一个 `*_test.go`？（`go test ./...` 出现 `[no test files]` 会让全量闸门判负）
8. 容器化 MySQL 探活必须用真实查询（如 `SELECT 1`）重试，不能用 `mysqladmin ping`（会命中初始化临时实例）；容器内连接需携带显式密码。
