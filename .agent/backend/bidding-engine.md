# 09 · 竞价引擎约束（internal/engine）

> 当写 `internal/engine`、改比价逻辑、调定向匹配、动淘汰原因、做竞价诊断时遵循本文件。
> 存储与计数边界见 `backend/tech-stack.md`，通用铁律见 `backend/constraints.md`。
> 竞价引擎是本项目**唯一被反复演示、也最容易被追问**的部分，规则写细一点值得。

## 1. 纯函数约束（最重要的一条）

`internal/engine` 必须是**纯函数集合**：

| 允许 | 禁止 |
|---|---|
| 入参结构体 → 返回值结构体 | 访问 `*gorm.DB`、Redis、HTTP |
| 读取入参里的配置字段 | 读全局变量、读环境变量 |
| 计算 eCPM、比较、排序、过滤 | 写日志以外的副作用（写库、发消息） |
| 用 `decimal.Decimal` 运算 | 用 `float64` 算金额 |

**为什么**：竞价是项目里唯一"每次请求都要跑、且结果必须可解释"的逻辑。一旦它内部去查库，就变成不可单测、不可复现、时延不可控的黑盒。数据由 `service` 层一次性查好塞进入参。

```go
// 正确：入参即全部上下文，出参即全部结果
func Run(ctx Context, cands []Candidate, cfg Config) Result

// 禁止：引擎自己去查库
func Run(db *gorm.DB, slotID int64) Result   // ❌
```

## 2. 六步链路：顺序固定，不可调整

```
1 定向过滤 → 2 底价过滤 → 3 eCPM 比价 → 4 选择赢家 → 5 回传创意 → 6 曝光扣费
```

| 步骤 | 做什么 | 淘汰条件 | 谁负责 |
|---|---|---|---|
| 1 定向过滤 | 六维定向（地域/兴趣/设备/网络/人群包/时段）+ 计划状态 + 账户状态 + 余额 | 定向不匹配、时段外、计划非启用、账户未通过/冻结、余额不足 | `engine` |
| 2 底价过滤 | 底价 = `max(平台底价, 广告位底价)` | 低于底价 | `engine` |
| 3 eCPM 比价 | 三种计费归一到 eCPM | — | `engine` |
| 4 选择赢家 | **先合约、后竞价**；竞价按 eCPM 降序，一价成交 | 合约已满则跳过 | `engine` |
| 5 回传创意 | 只回传 `已上线` 且尺寸匹配的创意 | 无合格创意 → 兜底 | `engine` |
| 6 曝光扣费 | 去重后扣费 + 分账快照 | 重复事件 | `service` + `event`（**不在引擎内**） |

> **第 6 步不在引擎里**。引擎只返回"谁赢了、为什么"，扣费由上报链路异步完成。把扣费塞进竞价同步链路会让 P95 直接崩。

## 3. eCPM 换算：公式固定，参数配置化

| 计费方式 | 公式 | 演示参数 |
|---|---|---|
| CPM | `eCPM = bid` | bid 由广告主设置 |
| CPC | `eCPM = bid × pCTR × 1000` | `pCTR = 0.02` |
| oCPX | `eCPM = bid × pCTR × pCVR × 1000` | `pCTR = 0.02`，`pCVR = 0.10` |

**硬规则**：

1. `pCTR` / `pCVR` **必须来自 `Config`**，禁止写死在函数里。需求文档把这两个值列为"待确认口径"，写死等于把未定的事定死了。
2. 全程 `decimal.Decimal`，禁止 `float64`。乘 1000 用 `decimal.NewFromInt(1000)`。
3. 除零保护：`pCTR=0` 时 CPC/oCPX 的 eCPM 为 0，不 panic。
4. 精度：eCPM 保留 4 位小数，四舍五入用 `decimal.Round(4)`。

```go
func (c Candidate) ECPM(cfg Config) decimal.Decimal {
    switch c.BidType {
    case BidCPM:  return c.Bid
    case BidCPC:  return c.Bid.Mul(cfg.PCTR).Mul(thousand)
    case BidOCPX: return c.Bid.Mul(cfg.PCTR).Mul(cfg.PCVR).Mul(thousand)
    }
    return decimal.Zero   // 未知计费类型：返回 0 并记淘汰原因，不 panic
}
```

## 4. 底价：必须取两边最大值

```go
floor := decimal.Max(cfg.PlatformFloor, slot.FloorPrice)
if ecpm.LessThan(floor) {
    rec.EliminateReason = ReasonBelowFloor   // "低于底价"
    continue
}
```

- **等于底价时通过**（`>=`），不是 `>`。
- 平台底价是全局配置，广告位底价是媒体配置，**两个都要读**。只读一个是最常见的错误（issue-log P7）。

## 5. 合约优先：顺序错了就是业务错

```
请求进入
  ↓
合约池有余量？（status=执行中 且 delivered < lock_count）
  ├─ 是 → 命中合约，ADX 候选不参与比价，返回合约创意
  └─ 否 → 进入 ADX 竞价池
```

**硬规则**：

1. 只有 `status = 执行中` 的合约参与。`待媒体确认` 的合约**一条流量都不占**（AC-13）。
2. 合约命中时**不进行 eCPM 比价**——合约是约定，不是竞价。硬要参与比价会造成合约欠量。
3. 合约余量判断与递增必须在**同一个 Lua 脚本**里完成（`tech-stack.md §2.2`），不允许"先查余量再递增"。
4. 达量后（Lua 返回 `-1`）立即转入 ADX，**不重试、不等待**。

## 6. 淘汰原因：每个落选候选都必须有

枚举固定，**不允许自由文本**（前端要按枚举渲染、诊断要按枚举聚合）：

| 枚举值 | 中文 | 触发点 |
|---|---|---|
| `targeting_mismatch` | 定向不匹配 | 步骤 1 |
| `outside_schedule` | 不在投放时段 | 步骤 1 |
| `account_inactive` | 账户未通过或已冻结 | 步骤 1 |
| `insufficient_balance` | 余额不足 | 步骤 1 |
| `below_floor` | 低于底价 | 步骤 2 |
| `no_valid_creative` | 无合格创意 | 步骤 5 |
| `size_mismatch` | 创意尺寸不匹配 | 步骤 5 |
| `daily_cap_reached` | 日限额已满 | 步骤 1 |
| `media_blacklisted` | 媒体在黑名单 | 步骤 1 |
| `contract_exhausted` | 合约已满（转竞价） | 步骤 4 |

**校验**：赢家以外的每个候选，`eliminate_reason` 必须非空且在枚举内；赢家的 `eliminate_reason` 必须为空。这条有单测（`engine_test.go`）。

## 7. 兜底

- 无赢家（候选全被淘汰 或 池为空）时返回**公益兜底创意**，`fallback = true`。
- 兜底**不产生扣费**，不写 `consumption`。
- 兜底开关是配置项（`cfg.EnableFallback`），关闭时返回空结果 + 明确状态码，**不许 500**。

## 8. 一价竞价（不做二价）

原型固定采用**一价**：赢家按自己的出价（换算后的 eCPM）成交，不按第二名的价格 +0.01。

- 理由：二价需要额外的策略解释，且与"分账快照按实际扣费额"的口径冲突。
- 若要改二价，属**计费口径变更**，必须走 `general/dev-plan.md §7` 并同步改需求文档与 AC-14 断言。

## 9. 性能约束

| 项 | 要求 |
|---|---|
| 单次竞价耗时 | 纯计算 ≤ 5ms（不含 IO） |
| 候选规模 | 单次 ≤ 200 个候选；超过先做粗筛（按 `ad_unit` 索引 + 状态过滤） |
| 禁止 | 引擎内 N+1 查询、引擎内发网络请求、引擎内同步写 Kafka |
| 内存分配 | 排序用预分配切片，避免每请求新建大对象（压测时看 GC） |

## 10. 可复现性（评测集）

- `scripts/bid_eval.py` 用**固定 100 条请求**跑竞价，输出每个请求的赢家与淘汰分布（该脚本随 F5.3 一起交付，当前尚未创建）。
- 同一份输入 + 同一份配置，结果必须**逐条一致**（这要求引擎是纯函数）。
- 评测集是 P3 阶段出口的一部分：**结果不可复现 = 引擎有隐藏状态**，必须查出来。

## 11. 竞价引擎一页速查

1. 引擎里有没有 `db` / `redis` / `http` / 全局变量？——有就拆出去。
2. 金额是 `decimal` 吗？`pCTR/pCVR` 是从 `Config` 读的吗？
3. 底价取了 `max(平台, 广告位)` 吗？等于底价是通过还是淘汰？
4. 合约是否**先于**竞价？`待媒体确认` 的合约有没有偷偷占流量？
5. 每个落选候选都有枚举内的 `eliminate_reason` 吗？
6. 无赢家时是兜底还是 500？
7. 同一份输入跑两遍，结果一样吗？
