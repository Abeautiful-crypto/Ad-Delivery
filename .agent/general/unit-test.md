# 04 · 模块单元测试强制规范

> **定位**：把"开发的模块要有单元测试"落成**逐模块可检查**的规则，并与本项目的覆盖率门禁（核心模块 ≥ **60%**）、`-race`、15 条 AC 断言对齐。
> **触发**：新建模块、往模块里加源文件、改模块行为、修 bug、补功能点。
> **配套**：`general/feature-gate.md`（S2/S3 读本文件的模块清单）、`general/dev-plan.md §5`（G2 门禁）。

## 1. 一句话规则

**每个被开发的模块都必须有单元测试；没有 `*_test.go`（或前端等价断言）的模块，功能点闸门直接 FAIL，不允许"先写实现、测试以后补"。**

## 2. 模块清单与对应测试文件

| 模块包 | 职责 | 必须存在的测试文件 | 测试重点 |
|---|---|---|---|
| `internal/engine` | 竞价核心：定向匹配、底价过滤、eCPM 换算、赢家选择、兜底 | `engine_test.go`、`ecpm_test.go`、`matcher_test.go` | 三种计费换算、`max(平台,广告位)` 底价、六维匹配、合约优先、淘汰原因非空 |
| `internal/model` | GORM 模型、合约/审核/账户状态机、枚举常量 | `model_test.go` | 合法迁移通过、非法迁移明确报错、终态不可再迁移 |
| `internal/store` | MySQL 访问、Redis 原子计数与幂等、MinIO | `store_test.go`、`redis_mock_test.go`、`mysql_mock_test.go` | 唯一索引冲突、Lua 计数精确、事务回滚、写失效 |
| `internal/service` | 账户/资质/投放/审核/合约/财务/报表的业务编排 | `account_test.go`、`campaign_test.go`、`audit_test.go`、`contract_test.go`、`billing_test.go` | 合约流量边界、幂等扣费、分账快照、结算单幂等 |
| `internal/event` | Kafka 生产/消费、事件去重 | `event_test.go` | 重复事件只计费一次、消费位点不丢 |
| `internal/middleware` | JWT、RBAC、限流、request_id | `auth_test.go`、`rbac_test.go` | 401/403 矩阵、角色 claim 不可伪造 |
| `internal/handler` | 四端路由分组、参数校验、错误码 | `handler_test.go`、`permission_test.go` | 四端路由不串、跨账户读不到数据、错误码一致 |
| `web/{admin,advertiser,media,consumer}` | Vue3 前端 | `*.spec.ts`（Vitest） | 路由守卫、表单校验、金额格式化、状态切换 |

> **豁免**：`cmd/*/main.go`（仅入口装配）、`deploy/sql/*.sql`（DDL）、`docs/`、纯生成文件。豁免清单**只允许这一条**，新增模块一律纳入检查，不得自行扩充。

## 3. 单元测试写法

| 规则 | 要求 |
|---|---|
| T1 一一对应 | 每个含业务源码的包至少 1 个 `*_test.go`；新增源文件要补对应测试，不能只堆在一个文件里 |
| T2 命名 | `Test<模块>_<行为>` 或 `TestEngine_<行为>` / `TestScenario<n>_<场景>` / `TestRule<n>_<规则>`，见名知义 |
| T3 表驱动 | eCPM 换算、状态机迁移、角色权限矩阵、底价边界用表驱动用例，一条断言一个用例名 |
| T4 零外部依赖 | 默认单测不得依赖真实 MySQL/Redis/Kafka；用 `go-sqlmock`、`miniredis`、内存 fake。真实集成测试须读 `AD_TEST_DSN`，未设置自动 `t.Skip` |
| T5 测试隔离 | 并行包不共用同一物理库；`AD_TEST_DSN` 与 `SERVICE_MYSQL_DSN` 指向不同库 |
| T6 竞态 | 涉及并发不变量（合约计数、幂等去重、结算幂等）的测试必须可用 `-race` 跑通 |
| T7 固定命令 | `go test -race -count=1 ./...`（`-count=1` 禁用缓存，避免假绿） |
| T8 覆盖率 | 提交前 `make coverage`：核心模块 ≥ **60%**；`engine` 与 `service/billing` 建议 ≥ 75% |

## 4. 必测不变量矩阵（每个功能点自己认领）

| 不变量 | 至少要有的一条断言 | 对应测试文件 |
|---|---|---|
| 合约不超量 | 100 并发对 `lock_count=100` 递增，最终值精确 = 100，第 101 次失败 | `store/redis_mock_test.go`、`service/contract_test.go` |
| 合约先于竞价 | 合约有余量时请求必中合约，ADX 候选不参与；余量为 0 时才进竞价 | `service/contract_test.go`、`engine/engine_test.go` |
| 确认前不占流量 | 合约状态为「待媒体确认」时，竞价链路完全看不到它 | `service/contract_test.go` |
| 幂等不重复扣费 | 同一 `request_id + impression` 上报 10 次，消费流水仅 1 条、金额只扣 1 次 | `service/billing_test.go` |
| 事件类型独立 | 同一 `request_id` 的 impression 与 click 各计一次，互不吞并 | `service/billing_test.go` |
| 分账快照 | 扣费后改分成比例，历史流水 `share_ratio` 不变 | `service/billing_test.go` |
| 金额精度 | `DECIMAL(18,4)` 累加 1000 次无误差（对比 float 会漂移的用例） | `service/billing_test.go` |
| 底价过滤 | 底价取 `max(平台底价, 广告位底价)`，等于底价时通过、小于时淘汰 | `engine/engine_test.go` |
| eCPM 归一 | CPM/CPC/oCPX 三种计费在同一 pCTR/pCVR 下换算结果符合公式 | `engine/ecpm_test.go` |
| 淘汰原因 | 每个落选候选的 `eliminate_reason` 非空，且取值在枚举内 | `engine/engine_test.go` |
| 审核状态机 | 待机审 → 待人工复核 → 已上线；驳回后重提必须回到待机审 | `service/audit_test.go` |
| 结算单幂等 | 同一 `media_id + period` 重复生成，只产出 1 张 | `service/billing_test.go` |
| 四端权限 | 广告主调合约确认 403、平台调合约创建 404/403、媒体调计划创建 403 | `handler/permission_test.go` |
| 数据隔离 | 广告主 A 的 token 查不到广告主 B 的计划 | `handler/permission_test.go` |

> 复杂不变量先写断言再写实现（`principles.md` 第 2 节 TDD 倾向）；断言可以先红，但闸门必须最终全绿。

## 5. 前端模块的等价要求

前端是 Vue3 + TS，引入 Vitest 成本低，因此**要求真单测**，不再走"用验收脚本代替"的豁免：

1. 每个 `web/*/src/` 下的 store 与关键组件必须有 `*.spec.ts`。
2. 路由守卫（`router/guard.ts`）必须有"未登录跳登录 / 角色不匹配跳 403"两个用例。
3. 金额格式化函数（`utils/money.ts`）必须有"分 → 元"精度用例，且**禁止在组件内做浮点算术**。
4. 四端共享的类型定义（`types/api.d.ts`）变更时，同步检查 `tsc --noEmit` 通过。

## 6. 检查命令

```bash
go test -race -count=1 ./...                      # 全量单测
go test -race -count=1 -run 'TestEngine' ./internal/engine   # 单模块
make coverage                                      # 覆盖率门禁 ≥60%
npm --prefix web/admin run test                    # 前端 Vitest
python .agent/scripts/feature_gate.py --feature F3.2         # 功能点闸门（内部会再查一次）
```

## 7. 与闸门的关系

`feature-gate.md` 的 S2/S3 检查项直接读本文件的模块清单与豁免规则。两者是同一件事的两面：**本文件规定"什么算有单测"，闸门规定"没有就不许往前走"**。
