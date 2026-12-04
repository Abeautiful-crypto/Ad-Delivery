# AI 开发工作流 · 阶段与功能点清单

> 机器可读版本：`.agent/workflow/features.json`（`scripts/feature_gate.py` 读取它）。
> 本文件负责**逐字段解释**：每个功能点为什么这么拆、对应哪个 WBS 任务与哪条 FR/AC、闸门怎么算通过。
> 每次开发只取**一个**功能点；`PASS` 之前不得取下一个（见 `general/feature-gate.md`）。
> 计划约束（阶段出口、周检查点、可砍与红线）见 `general/dev-plan.md`。

## 一、阶段划分（按依赖顺序，不可跳阶段）

| 阶段 | 主题 | 功能点 | 进入条件 | 阶段出口 |
| --- | --- | --- | --- | --- |
| 0 | P0 设计与验证 | F0.1 → F0.2 → F0.3 → F0.4 → F0.5 | — | `schema.sql` 可执行、OpenAPI 产出、**Lua 计数 Demo 并发 100 次精确 = 100**、compose 五容器 healthy |
| 1 | P1 基础骨架 | F1.1 → F1.2 → F1.3 → F1.4 → F1.5 | P0 全 PASS | 登录返回 JWT、401/403 生效、Swagger 可访问、三端骨架可切换 |
| 2 | P2 投放与审核 | F2.1 → F2.2 → F2.3 → F2.4 → F2.5 → F2.6 | F1.2 + F1.3 PASS | 创意上传回显 → 机审 → 人工复核 → 已上线 全链路可走，时间线可查 |
| 3 | P3 变现与竞价 | F3.1 → F3.2 → F3.3 → F3.4 → F3.5 → F3.6 → F3.7 → F3.8 | F2.3 + F3.1 PASS | 六步竞价返回创意且每个落选有淘汰原因；合约确认前后流量边界正确 |
| 4 | P4 财务报表与联调 | F4.1 → F4.2 → F4.3 → F4.4 → F4.5 → F4.6 → F4.7 | F3.8 + F3.6 PASS | 重复曝光上报 10 次只扣 1 次；分账快照可查；四端越权用例全被拒 |
| 5 | P5 测试与交付 | F5.1 → F5.2 → F5.3 → F5.4 → F5.5 | F4.1 + F4.7 PASS | 覆盖率 ≥60%、20 并发 P95 达标、干净环境 10 分钟起服务、15 条 AC 全过 |

> **P0 的 F0.4（Lua 计数 Demo）是硬前置**：它没 PASS，F3.6（合约流量池）一律不许开工。
> 这是 `general/dev-plan.md §4` 的 W1 硬节点，也是本项目最容易返工的地方。

## 二、四向追溯总表

| ID | 阶段 | 功能点 | WBS | FR / 规则锚点 | AC | 前置 |
| --- | --- | --- | --- | --- | --- | --- |
| F0.1 | 0 | 需求走查与待确认口径冻结 | T01 | general/dev-plan.md §7 / 需求文档 §8.2 待确认清单 | — | — |
| F0.2 | 0 | 库表 DDL、索引与唯一约束 | T02 | backend/tech-stack.md §1.1 / 铁律 2、11 | — | F0.1 |
| F0.3 | 0 | 接口契约与 OpenAPI 编写 | T03 | backend/constraints.md §5 / 开发计划 6.2 | — | F0.1 |
| F0.4 | 0 | Redis Lua 原子计数 Demo（P0 硬出口） | T04 | backend/tech-stack.md §2.2 / 铁律 3 / 开发计划 P0 出口 | — | F0.2 |
| F0.5 | 0 | compose 编排与容器健康检查 | T05 | 开发计划 9.2 / P0 出口 | — | F0.2 |
| F1.1 | 1 | Go 工程骨架与路由分组 | T06 | backend/constraints.md §1 | — | F0.3 |
| F1.2 | 1 | JWT 登录与 RBAC 中间件 | T07 | backend/constraints.md 铁律 10 / frontend/permission.md §2 | AC-12 | F1.1 |
| F1.3 | 1 | 统一响应、错误码与异常恢复 | T08 | backend/constraints.md §5 | — | F1.1 |
| F1.4 | 1 | 配置、日志与 request_id 透传 | T09 | backend/constraints.md §6 | — | F1.1 |
| F1.5 | 1 | 三端 SPA 骨架与路由守卫 | T10 | frontend/permission.md §3 / frontend/code-style.md §1 | — | F0.3 |
| F2.1 | 2 | 广告主账户、资质与充值 | T11 | FR-A01~A03 / 铁律 1、12 | AC-01 | F1.2、F1.3 |
| F2.2 | 2 | 广告计划 CRUD 与预算控制 | T12 | FR-A04 / 铁律 1 | AC-02 | F2.1 |
| F2.3 | 2 | 广告单元与六维定向配置 | T13 | FR-A05、FR-A07 / 需求文档 §6.1 | AC-03 | F2.2 |
| F2.4 | 2 | 创意上传与 MinIO 接入 | T14 | backend/tech-stack.md §4 | — | F2.2 |
| F2.5 | 2 | 审核状态机与机审规则引擎 | T15 | 铁律 8 / 开发计划 5.4 / BR-08 | AC-08 | F2.4 |
| F2.6 | 2 | 审核工作台与时间线留痕 | T16 | FR-A13、FR-P03 | AC-08 | F2.5 |
| F3.1 | 3 | 广告位注册与规格/底价配置 | T17 | FR-M02、FR-M04 / 铁律 7 | AC-06 | F1.4 |
| F3.2 | 3 | 定向匹配器（六维内存规则） | T18 | backend/bidding-engine.md §2 步骤1 | AC-03、AC-09 | F2.3 |
| F3.3 | 3 | eCPM 换算与比价器 | T19 | backend/bidding-engine.md §3 / BR-14 | AC-09 | F3.2 |
| F3.4 | 3 | 底价过滤与瀑布流模式 | T20 | backend/bidding-engine.md §4 / 铁律 7 / BR-13 | AC-09 | F3.1、F3.3 |
| F3.5 | 3 | 六步竞价编排与淘汰原因 | T21 | backend/bidding-engine.md §2、§6 / BR-13~16 | AC-14 | F3.4 |
| F3.6 | 3 | 合约三方流转与优先流量池 | T22 | backend/constraints.md 铁律 3、4、9 / 开发计划 5.1 | AC-13 | F2.2、F3.1、F0.4 |
| F3.7 | 3 | 曝光/点击/转化事件上报 | T23 | backend/tech-stack.md §3 / FR-C02~C04 | AC-11 | F3.5 |
| F3.8 | 3 | Kafka 生产消费与幂等去重 | T24 | backend/tech-stack.md §3.2 / 铁律 5 | AC-15 | F3.7 |
| F4.1 | 4 | 分账快照与消费流水 | T25 | backend/constraints.md 铁律 6、12 / 开发计划 5.3 | AC-15 | F3.8 |
| F4.2 | 4 | 结算单生成与对账任务 | T26 | backend/constraints.md 铁律 11 / BR-15 | AC-07 | F4.1 |
| F4.3 | 4 | 多维报表与下钻查询 | T27 | FR-P08、FR-A09~A10 | AC-04、AC-10 | F4.1 |
| F4.4 | 4 | 投放诊断页（淘汰原因） | T28 | FR-A11、FR-P11 / backend/bidding-engine.md §6 | AC-14 | F3.5 |
| F4.5 | 4 | 风控合规与字段脱敏 | T29 | FR-P09、FR-P10 | AC-12 | F1.4 |
| F4.6 | 4 | C 端四类触点与落地页 | T30 | FR-C01、FR-C05 | AC-11 | F3.7 |
| F4.7 | 4 | 四端权限隔离联调 | T31 | frontend/permission.md §2 / 铁律 9、10 | AC-12 | F1.2、F3.6 |
| F5.1 | 5 | Go 单测补齐与覆盖率 ≥60% | T32 | general/unit-test.md §3 T8 / 开发计划 G2 | — | F3.5、F4.1 |
| F5.2 | 5 | 前端 Vitest 与交互回归 | T33 | general/unit-test.md §5 | — | F4.7 |
| F5.3 | 5 | 竞价评测集 100 条可复现 | T34 | backend/bidding-engine.md §10 | AC-14 | F3.5 |
| F5.4 | 5 | 20 并发压测与调优 | T35 | general/dev-plan.md §5 G5 / general/acceptance.md §5 | — | F5.1 |
| F5.5 | 5 | 干净环境部署复演与演示脚本 | T36 | general/dev-plan.md §2 P5 出口 / G6 | — | F5.4 |

## 三、按阶段展开

### P0 设计与验证（W1 / 5 人日）

| ID | 功能点 | 模块 | 必写测试 | 断言 | 前置 |
| --- | --- | --- | --- | --- | --- |
| F0.1 | 需求走查与待确认口径冻结 | — | `docs/待确认口径清单.md`、`docs/原型差异表.md` | 7 项待确认口径逐条有结论或标注『待需求方答复』；四份原型与需求文档的差异逐项列出 | — |
| F0.2 | 库表 DDL、索引与唯一约束 | — | `deploy/sql/001_init.up.sql` | 11 张核心表齐备；consumption 有 UNIQUE(request_id, event_type)；settlement 有 UNIQUE(media_id, period)；金额列均为 DECIMAL(18,4) | F0.1 |
| F0.3 | 接口契约与 OpenAPI 编写 | — | `docs/api-contract.md`、`docs/openapi.yaml` | 14 个核心接口齐备；四端接口分组清晰；错误码表与 constraints.md §5 一致 | F0.1 |
| F0.4 | Redis Lua 原子计数 Demo（P0 硬出口） | `internal/store` | `internal/store/lua_test.go` | 100 并发递增后值精确等于 100；超过 lock_count 时返回 -1 且不超量；首次递增设置 TTL | F0.2 |
| F0.5 | compose 编排与容器健康检查 | — | `deploy/docker-compose.yml`、`.env.example` | mysql/redis/kafka/minio/nginx 五个服务齐备；均配置 healthcheck；.env.example 无真实密钥 | F0.2 |

### P1 基础骨架（W2 / 5 人日）

| ID | 功能点 | 模块 | 必写测试 | 断言 | 前置 |
| --- | --- | --- | --- | --- | --- |
| F1.1 | Go 工程骨架与路由分组 | `internal/handler` | `internal/handler/handler_test.go` | 四端路由分组互不串；健康检查接口可用；engine 包不依赖 store | F0.3 |
| F1.2 | JWT 登录与 RBAC 中间件 | `internal/middleware` | `internal/middleware/auth_test.go`、`internal/middleware/rbac_test.go` | 无 token 返回 401；角色不匹配返回 403；请求体里的角色字段被忽略；claim 中的 role 不可被前端伪造 | F1.1 |
| F1.3 | 统一响应、错误码与异常恢复 | `internal/handler` | `internal/handler/handler_test.go` | 响应结构为 code/message/data/request_id；panic 被恢复且返回 500 不泄露堆栈；六类错误码与文档一致 | F1.1 |
| F1.4 | 配置、日志与 request_id 透传 | `internal/middleware` | `internal/middleware/logging_test.go` | 每个请求生成 request_id；日志为结构化 key=value；request_id 进入下游与 Kafka 消息头 | F1.1 |
| F1.5 | 三端 SPA 骨架与路由守卫 | `web/admin`、`web/advertiser`、`web/media` | `web/shared/src/router/guard.spec.ts` | 未登录跳登录页；角色不匹配跳 403 页；角色从 /auth/me 获取，不读 localStorage | F0.3 |

### P2 投放与审核（W3–W4 / 10 人日）

| ID | 功能点 | 模块 | 必写测试 | 断言 | 前置 |
| --- | --- | --- | --- | --- | --- |
| F2.1 | 广告主账户、资质与充值 | `internal/service` | `internal/service/account_test.go` | 注册后状态为待审核；充值后余额为 DECIMAL 精确值；充值流水 +1 且只增不改；余额不足创建计划被拒 | F1.2、F1.3 |
| F2.2 | 广告计划 CRUD 与预算控制 | `internal/service` | `internal/service/campaign_test.go` | 计划-单元-创意父子关系正确；预算字段为 DECIMAL；删除计划时子资源不成孤儿 | F2.1 |
| F2.3 | 广告单元与六维定向配置 | `internal/service` | `internal/service/unit_test.go` | 六维定向字段齐全可序列化；出价类型限定在 CPM/CPC/oCPX；日限额必须 > 0 | F2.2 |
| F2.4 | 创意上传与 MinIO 接入 | `internal/store` | `internal/store/minio_test.go` | 图片 ≤2MB 且格式白名单校验；DB 只存 object_key 与 sha256；资质文件走私有桶 + 预签名 URL（≤15min） | F2.2 |
| F2.5 | 审核状态机与机审规则引擎 | `internal/service`、`internal/model` | `internal/service/audit_test.go` | 待机审→待人工复核→已上线 合法；非法迁移返回 ErrIllegalTransition；驳回后重提必须回到待机审；极限词命中进入人工复核 | F2.4 |
| F2.6 | 审核工作台与时间线留痕 | `web/admin` | `web/admin/src/views/audit/audit.spec.ts` | 时间线含 from/to/操作人/原因/时间；驳回原因可查；重提后时间线出现新的一轮 | F2.5 |

### P3 变现与竞价（W5–W6 / 10 人日）

| ID | 功能点 | 模块 | 必写测试 | 断言 | 前置 |
| --- | --- | --- | --- | --- | --- |
| F3.1 | 广告位注册与规格/底价配置 | `internal/service` | `internal/service/slot_test.go` | 广告位含尺寸/底价/模式；改底价后下一次竞价立即生效；模式限定在竞价/瀑布流 | F1.4 |
| F3.2 | 定向匹配器（六维内存规则） | `internal/engine` | `internal/engine/matcher_test.go` | 六维任一不匹配即淘汰；时段边界包含起止；账户冻结/余额不足即淘汰；淘汰原因落在枚举内 | F2.3 |
| F3.3 | eCPM 换算与比价器 | `internal/engine` | `internal/engine/ecpm_test.go` | CPM=bid；CPC=bid×pCTR×1000；oCPX=bid×pCTR×pCVR×1000；pCTR/pCVR 从 Config 读，不写死；全程 decimal，无 float | F3.2 |
| F3.4 | 底价过滤与瀑布流模式 | `internal/engine` | `internal/engine/floor_test.go` | 底价取 max(平台, 广告位)；等于底价通过、小于淘汰；瀑布流按预设顺序询问而非比价 | F3.1、F3.3 |
| F3.5 | 六步竞价编排与淘汰原因 | `internal/engine` | `internal/engine/engine_test.go` | 六步顺序固定；赢家无淘汰原因、落选均有枚举内原因；无赢家时兜底且不扣费；同输入两次结果一致（纯函数） | F3.4 |
| F3.6 | 合约三方流转与优先流量池 | `internal/service`、`internal/model` | `internal/service/contract_test.go` | 待媒体确认不占流量；确认后进入优先池且计数原子递增；达量后释放回 ADX；平台无发起合约接口；100 并发不超量 | F2.2、F3.1、F0.4 |
| F3.7 | 曝光/点击/转化事件上报 | `internal/handler` | `internal/handler/event_test.go` | 三类事件各自落库；上报接口不阻塞竞价链路；缺 request_id 直接 400 | F3.5 |
| F3.8 | Kafka 生产消费与幂等去重 | `internal/event` | `internal/event/event_test.go` | 分区键为 request_id；重投不重复扣费；落库成功后才 commit 位点；失败进 DLQ 不静默丢弃 | F3.7 |

### P4 财务报表与联调（W7–W8 / 10 人日）

| ID | 功能点 | 模块 | 必写测试 | 断言 | 前置 |
| --- | --- | --- | --- | --- | --- |
| F4.1 | 分账快照与消费流水 | `internal/service` | `internal/service/billing_test.go` | 扣费瞬间快照 share_ratio；改比例不影响历史流水；流水无 UPDATE/DELETE；DECIMAL 累加 1000 次无误差 | F3.8 |
| F4.2 | 结算单生成与对账任务 | `internal/service` | `internal/service/settlement_test.go` | 结算金额 = Σ(消费 × 快照比例)；同 media_id+period 只产出 1 张；定时任务重跑幂等 | F4.1 |
| F4.3 | 多维报表与下钻查询 | `internal/service` | `internal/service/report_test.go` | 报表求和与流水一致；四端只能看自己维度的数据；ROI 分母为 0 时不出现 Inf | F4.1 |
| F4.4 | 投放诊断页（淘汰原因） | `web/admin` | `web/admin/src/views/diagnosis/diagnosis.spec.ts` | 每个候选都显示 eCPM 与淘汰原因；按原因分组统计；不隐藏落选候选 | F3.5 |
| F4.5 | 风控合规与字段脱敏 | `internal/middleware`、`internal/service` | `internal/middleware/mask_test.go` | 手机号中间四位脱敏；操作日志含操作人/IP/动作；黑名单媒体被拒 | F1.4 |
| F4.6 | C 端四类触点与落地页 | `web/consumer` | `web/consumer/src/touch.spec.ts` | 开屏/信息流/Banner/激励视频四类可展示；曝光与点击各自回传；无广告可投时走公益兜底 | F3.7 |
| F4.7 | 四端权限隔离联调 | `internal/handler` | `internal/handler/permission_test.go` | 广告主确认合约 403；媒体创建计划 403；平台创建合约 404；跨账户查资源 404；越权时数据库无状态变化 | F1.2、F3.6 |

### P5 测试与交付（W9–W10 / 10 人日）

| ID | 功能点 | 模块 | 必写测试 | 断言 | 前置 |
| --- | --- | --- | --- | --- | --- |
| F5.1 | Go 单测补齐与覆盖率 ≥60% | — | — | 核心模块覆盖率 ≥60%；engine 与 service/billing ≥75%；go test -race -count=1 ./... 全绿 | F3.5、F4.1 |
| F5.2 | 前端 Vitest 与交互回归 | — | — | 四端 vitest 全绿；tsc --noEmit 通过；eslint 无 error | F4.7 |
| F5.3 | 竞价评测集 100 条可复现 | — | — | 100 条请求逐条产出赢家与淘汰分布；两次运行结果完全一致；合约优先于竞价的分配比例正确 | F3.5 |
| F5.4 | 20 并发压测与调优 | — | — | 竞价 P95 ≤300ms；曝光上报 P95 ≤200ms；压测期间零重复扣费、零负余额 | F5.1 |
| F5.5 | 干净环境部署复演与演示脚本 | — | — | 克隆后 10 分钟内起全栈；15 条 AC 全过；8 分钟演示路径可走完 | F5.4 |

## 四、类型说明

| type | 含义 | 闸门范围 |
| --- | --- | --- |
| `doc` | 交付物是文档/SQL/编排文件 | S1 前置 + S3 文件存在且非空 + S4 自定义命令 + S8 证据 |
| `unit` | 交付物是代码 + 单测 | S1–S5 + S8 |
| `gate` | 阶段/交付级门禁（覆盖率、评测、压测、部署） | S1 + S4 + S6/S7 + S8 |

> `doc` 型功能点（F0.1–F0.3、F0.5）不需要 `go test`，但**必须有真实产出文件**，
> 空文件或占位内容视为未完成。`gate` 型的命令失败即整体 FAIL，不允许只挑一个命令跑。
