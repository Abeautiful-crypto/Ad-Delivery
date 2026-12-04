# 08 · 技术栈约束（Tech Stack）

> 当涉及选型、落库、加缓存、接 MySQL/Redis/Kafka/MinIO、写迁移、调连接池时遵循本文件。
> 本项目的核心难点是**流量边界与账务一致性**（合约计数、幂等扣费、分账快照、结算幂等），
> 所以技术栈的用法必须服务于"同一笔事件只产生一个结果"，而不是为用而用。
> Go 工程结构与编码铁律见 `backend/constraints.md`，竞价算法见 `backend/bidding-engine.md`。

## 0. 技术栈总表

| 组件 | 选型 | 职责 | 是否真相源 |
|---|---|---|---|
| 后端语言 | **Go 1.22.x** + Gin 1.10 + GORM 1.25 | 四端 API、业务编排、竞价引擎 | — |
| 持久化 | **MySQL 8.0** | 账户、计划、单元、创意、广告位、合约、流水、结算单 | ✅ **是** |
| 缓存 / 原子计数 | **Redis 7.2** | 合约锁定计数、日预算扣减、幂等标记、黑名单、会话 | ❌ 否（除计数器外） |
| 事件流 | **Kafka 3.7（KRaft）** | 曝光/点击/转化/合约交付事件 | ❌ 否（可重放，DB 落库后才是真相） |
| 对象存储 | **MinIO** | 创意图片、资质材料 | ❌ 否（DB 只存 URL 与哈希） |
| 定时任务 | **gocron 1.6**（worker 进程内） | 结算单生成、报表聚合、过期清理 | — |
| 日志 / 配置 | **Zap 1.27 / Viper 1.19** | 结构化日志（带 `request_id`）、配置加载 | — |

> **一句话**：MySQL 是唯一的账；Redis 是计数器与开关；Kafka 是管道；MinIO 是仓库。

---

## 1. MySQL（真相源）

### 1.1 Schema 要点（与 `backend/constraints.md` 铁律对齐）

- **金额**：一律 `DECIMAL(18,4)`。**禁止** `FLOAT`/`DOUBLE`；也禁止用 `BIGINT` 存"分"再在应用层换算（本项目口径是元，直接 `DECIMAL`）。
- **计数**：`lock_count` / `delivered` 用 `BIGINT`；合约达量判断 `delivered >= lock_count`。
- **幂等**：`consumption` 建 `UNIQUE(request_id, event_type)`——这是重复扣费的最后一道防线。
- **结算幂等**：`settlement` 建 `UNIQUE(media_id, period)`。
- **合约唯一**：`contract` 建 `UNIQUE(campaign_id, media_id)`，防同一计划对同一媒体重复发起。
- **余额非负**：`advertiser` 加 `CHECK(balance >= 0)`（MySQL 8.0.16+ 生效）。
- **时间**：`DATETIME(3)`，UTC 存储；事件去重依赖毫秒精度，秒级会误判。
- **软删除**：业务表用 `deleted_at`；**流水表不用软删除**（只增不改，见铁律 12）。

### 1.2 核心表清单

| 表 | 关键字段 | 设计意图 |
|---|---|---|
| `advertiser` | id, company, account_status, qual_status, balance, credit, frozen | 账户状态与资质状态**分离**，避免审核与冻结互相覆盖 |
| `campaign` | id, advertiser_id, budget, period_start/end, target, status | 计划层只管预算、时段、目标，不掺定向 |
| `ad_unit` | id, campaign_id, targeting_json, bid_type, bid, daily_cap | 单元是竞价最小单位；定向用 JSON 便于扩维 |
| `creative` | id, unit_id, image_url, landing_url, audit_status, size | 创意单独过审；`size` 用于竞价时匹配广告位 |
| `audit_timeline` | id, creative_id, from_status, to_status, reason, operator | 审核留痕，驳回原因可追溯 |
| `media_slot` | id, media_id, size, floor_price, mode, status | 广告位；`mode` ∈ {竞价, 瀑布流}，`floor_price` 参与底价取 max |
| `contract` | id, campaign_id, media_id, lock_count, delivered, status | `lock_count` 与 `delivered` 分离，便于算欠量 |
| `bid_request` | id, slot_id, ts, winner_id, fallback | 竞价请求快照，投放诊断的数据源 |
| `bid_candidate` | id, request_id, unit_id, ecpm, eliminate_reason | 候选与淘汰原因，FR-P11 的直接来源 |
| `consumption` | id, request_id, event_type, amount, share_ratio, created_at | 消费流水；`share_ratio` 是快照；`UNIQUE(request_id, event_type)` |
| `settlement` | id, media_id, period, amount, status | 结算单；`UNIQUE(media_id, period)` |

### 1.3 事务与一致性

- 跨表一致的操作（创建计划+单元、扣费+写流水、生成结算单+更新状态）必须包在**一个事务**内。
- 强一致靠 **DB 约束 + 事务 + 条件更新**，不靠应用层内存锁。
- **禁止长事务**：竞价链路内不允许开事务（竞价只读，扣费异步）。

### 1.4 禁止项

- 禁止用 Redis 计数替代 MySQL 的余额（余额只在 MySQL，Redis 只做热点读缓存）。
- 禁止手改生产库 schema，必须走迁移脚本（`deploy/sql/`）。
- 禁止在 `consumption` 上做 UPDATE（冲正用反向流水）。

---

## 2. Redis（计数器与开关，非账本）

### 2.1 用途边界

| 用途 | 键设计 | 说明 |
|---|---|---|
| 合约锁定计数 | `contract:lock:{contract_id}` | Lua 原子递增，返回是否超量 |
| 合约已交付计数 | `contract:delivered:{contract_id}` | Lua 原子递增，达量后置灰 |
| 日预算扣减 | `budget:{unit_id}:{yyyymmdd}` | Lua 原子扣减，返回是否超限；TTL 到次日 |
| 幂等标记 | `idem:{request_id}:{event_type}` | `SETNX` + TTL 24h；与 MySQL 唯一索引双保险 |
| 黑名单 / 流量质量 | `blacklist:media`、`quality:{media_id}` | Set / String，命中即拒绝 |
| 会话 | `sess:{token}` | 存角色与主体 ID，供中间件读取 |

### 2.2 合约计数的 Lua 脚本（必须这样写）

```lua
-- KEYS[1] = contract:delivered:{id}   ARGV[1] = lock_count   ARGV[2] = ttl
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
local lock = tonumber(ARGV[1])
if cur >= lock then
  return -1                      -- 已达量，调用方必须转入 ADX
end
local nxt = redis.call('INCR', KEYS[1])
if nxt == 1 then redis.call('EXPIRE', KEYS[1], ARGV[2]) end
if nxt > lock then
  redis.call('DECR', KEYS[1])    -- 回退，绝不超量
  return -1
end
return nxt
```

- **必须用 `EVALSHA`**（启动时 `SCRIPT LOAD` 缓存 SHA），不要每次传脚本。
- 返回值语义固定：`>0` 成功（返回当前已交付数），`-1` 已达量。
- 禁止在 Go 侧用 `GET` + `INCR` 两步拼出这个逻辑。

### 2.3 禁止项

- 禁止把 Redis 当余额账本（丢数据即错账）。
- 禁止只用 Redis 去重而 MySQL 无唯一索引（Redis 重启会失守）。
- 禁止用 `KEYS *` 扫描（生产用 `SCAN`）。
- 禁止无 TTL 的幂等键（内存会无限增长）。

---

## 3. Kafka（事件流）

### 3.1 主题规划

| 主题 | 生产者 | 消费者 | 分区键 | 用途 |
|---|---|---|---|---|
| `ad.impression` | 曝光上报接口 | 计费服务 / 报表聚合 | `request_id` | 扣费与曝光统计 |
| `ad.click` | 点击上报接口 | 报表聚合 / 反作弊 | `request_id` | CPC 计费与 CTR |
| `ad.conversion` | 转化回传接口 | 报表聚合 / oCPX 调价 | `request_id` | ROI 与转化率 |
| `contract.delivery` | 竞价引擎 | 合约状态更新 | `contract_id` | 已交付计数递增 |

### 3.2 硬规则

- **分区键必须是 `request_id`（或 `contract_id`）**，保证同一请求的事件进同一分区、按序消费。用随机键会导致乱序扣费。
- 消费端必须**幂等**：即使 Kafka 重投（at-least-once），也不能重复扣费——靠 `consumption` 唯一索引兜底，不是靠"应该不会重投"。
- 手动提交位点，**业务落库成功后再 commit**；落库失败不 commit，让它重投。
- 消息体带 `request_id`、`event_type`、`occurred_at`（毫秒时间戳）、`payload`。
- 死信处理：连续失败 N 次写入 `ad.dlq`，并告警；**不许静默丢弃**。

### 3.3 禁止项

- 禁止在竞价同步链路里等 Kafka 写入结果（竞价必须同步返回，事件异步发）。
- 禁止自动提交位点。
- 禁止用 Redis Stream 替代（已选 Kafka，换掉要按 `general/dev-plan.md §7` 走变更）。

---

## 4. MinIO（对象存储）

- 桶规划：`creatives`（创意图片）、`qualifications`（资质材料）。
- DB 只存 `object_key` 与 `sha256`，**不存二进制**。
- 上传限制：图片 ≤ 2MB，格式 ∈ {jpg, png, webp}；超限直接拒。
- 资质材料为敏感文件：**私有桶 + 预签名 URL**（有效期 ≤ 15 分钟），禁止公开读。
- 文件名用 `{uuid}.{ext}`，不用原始文件名（防路径穿越与中文编码问题）。

---

## 5. 连接池与迁移

| 项 | 建议 |
|---|---|
| MySQL | `SetMaxOpenConns(50)`、`SetMaxIdleConns(10)`、`SetConnMaxLifetime(30m)`；压测后按实际调 |
| Redis | `PoolSize(50)`、读写超时 200ms；**超时必须显式失败**，不许无限等 |
| Kafka | `sarama` 生产端 `RequiredAcks=WaitForLocal`，消费端 `MaxProcessingTime` 按批处理耗时设 |
| 迁移 | 每次 schema 变更写 `deploy/sql/00X_xxx.up.sql` + `down.sql`，提交前执行 |

---

## 6. 技术栈相关禁止项速查

1. 余额真相只在 MySQL，Redis 只做计数与缓存。
2. 幂等必须 MySQL 唯一索引兜底，Redis 去重只是第一道。
3. 金额永远 `DECIMAL(18,4)`，不用浮点类型。
4. 合约计数必须 Lua 原子，禁止先读后写。
5. Kafka 分区键必须 `request_id`，禁止随机。
6. 素材只存 MinIO + DB 存 key，禁止 DB 存二进制。
7. 不引入 Elasticsearch / ClickHouse（一期）/ gRPC / 独立任务队列——已评估否决，见开发计划 3.2。

---

## 7. 与 `backend/constraints.md` 的衔接

本文件是铁律表的**落地载体**：

| 铁律 | 本文件对应 |
|---|---|
| 1 金额类型 | §1.1 `DECIMAL(18,4)` |
| 2 唯一索引兜底 | §1.1 `UNIQUE(request_id, event_type)` |
| 3 合约计数原子 | §2.2 Lua 脚本 |
| 5 幂等先于扣费 | §2.1 `idem:` 键 + §3.2 消费幂等 |
| 6 分账快照 | §1.2 `consumption.share_ratio` |
| 11 结算单幂等 | §1.1 `UNIQUE(media_id, period)` |
| 12 流水只增不改 | §1.4 禁止 UPDATE |
