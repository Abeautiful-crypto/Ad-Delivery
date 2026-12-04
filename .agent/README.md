# 广告投放与程序化变现系统 · AI 开发约束（总索引）

> 本目录是本项目 AI 辅助开发的"宪法"合集，按 `general` / `backend` / `frontend` / `workflow` 分文件夹存放，按需加载。
> 配套加载入口：项目 Skill `ad-dev-rules`（触发词见各文件头），它会先读本索引再跳转对应文件。
> 需求锚点：`docs/北京云合生科技广告投放与程序化变现_需求分析文档_含术语表_已更新.docx`（37 FR / 16 BR / 15 AC）。
> 计划锚点：`docs/北京云合生科技广告投放与程序化变现_项目开发计划.docx`（10 周 / 50 人日 / 6 阶段 / 36 WBS / 6 门禁）。

## 目录与何时读

| 文件 | 负责什么 | 什么时候读 |
|---|---|---|
| `general/principles.md` | 不分前后端的总纲：合约优先于竞价、幂等先于扣费、闭环优先、问题沉淀机制、AI 行为准则 | 每次开发任务开始前都要过一遍 |
| **`general/dev-plan.md`** | **开发计划约束**：10 周 / 50 人日 / 6 阶段基线，阶段出口可验证化，四向追溯，周检查点，范围冻结，可砍与红线，变更流程 | **每阶段开始、每周复盘、任何"要延期/要加需求"的场合** |
| `general/feature-gate.md` | 逐功能点测试闸门：状态机、S1–S8 检查项、证据格式、失败处理 | 每个功能点写完、跑闸门前 |
| `general/unit-test.md` | 哪些模块必须有单测、怎么写、覆盖率门槛（≥60%，非 85%） | 新建模块、加源文件、补测试时 |
| `general/acceptance.md` | 提交前通用门槛 + 15 条 AC 断言清单 + 自动化验收 | 完成功能自测、提交前 |
| `general/git-convention.md` | `[类型] [版本号] [编号] 描述`（feat/fix/hotfix/opt/docs/test） | 每次提交前 |
| `general/issue-log.md` | bug/竞态/歧义先写再修；顶部预置 P1–P9 预防性坑 | 遇到任何问题，先打开它 |
| `backend/constraints.md` | Go 工程结构 + 12 条编码铁律（金额/幂等/合约计数/状态机/权限/事件） | 写后端代码、加接口、改状态机、动账务时 |
| `backend/tech-stack.md` | MySQL / Redis / Kafka / MinIO 的职责边界与一致性策略 | 选型、落库、加缓存、写迁移、调连接池时 |
| `backend/bidding-engine.md` | 竞价引擎约束：纯函数、eCPM 归一、六步淘汰、合约优先、降级 | 写 `internal/engine`、改比价逻辑、调定向匹配时 |
| `frontend/code-style.md` | 前端目录/命名/状态单一来源/金额展示/类型契约/禁止项 | 写页面、写组件、改交互时 |
| `frontend/ui-style.md` | 原型视觉基调（深绿 `#087d62`）、高密度表格、反馈与状态可视化 | 调样式、加页面、做视觉时 |
| `frontend/permission.md` | 四端路由守卫、数据隔离、越权演示三条硬边界 | 涉及角色/权限/登录时 |
| `workflow/feature-points.md` | 阶段划分与功能点逐字段解释（人读） | 领任务、确认前置依赖时 |
| `workflow/features.json` | 功能点清单（机器可读，`scripts/feature_gate.py` 读它） | 跑闸门、查前置时 |
| `workflow/progress.md` | 功能点状态与周检查点（人读总览） | 每次闸门通过/失败后更新 |
| `scripts/feature_gate.py` | 闸门执行器：一条命令、一个退出码、一份证据 | 每个功能点写完 |

## 一页速查（开发前默念）

1. 这次改动对应哪条 FR / 哪条状态机迁移？——**答不上来就不做**（`general/dev-plan.md §3` 四向追溯）。
2. 合约计数是 Redis Lua 原子递增吗？合约是否**先于**竞价占用流量？——不是就打回（`backend/constraints.md` 铁律 3、4）。
3. 曝光/点击/转化是**先按 `request_id + 事件类型` 去重、再扣费**吗？分账比例是扣费瞬间快照吗？（铁律 5、6）
4. 金额是 `DECIMAL(18,4)` 吗？全程没有 `float64` 吗？（铁律 1）
5. 权限是服务端判定的吗？广告主能确认合约、平台能发起合约、媒体能建计划——只要有一条成立就是越权（`frontend/permission.md`）。
6. 这个功能点跑过闸门了吗？`gate-records/<ID>.json` 里是 `PASS` 吗？——**没有证据 = 没做**（`general/feature-gate.md`）。

## 前提假设

- 后端：**Go 1.22.x**（`go.mod` 写 `go 1.22`，不升 1.23）+ Gin + GORM；单体后端，竞价引擎同进程内存计算。
- 存储：**MySQL 8.0** 为业务真相源；**Redis 7.2** 只做原子计数/幂等标记/会话；**Kafka 3.7（KRaft）** 承载行为事件；**MinIO** 存素材与资质。
- 前端：Vue 3 + TypeScript + Vite + Element Plus，四个应用（admin / advertiser / media / consumer）。
- 金额：统一 `DECIMAL(18,4)`，Go 侧用 `shopspring/decimal`，**禁止 float**。
- 权限：服务端 JWT claim 写角色，**前端传的角色标识一律忽略**。
- 需求锚点：`docs/` 下需求分析 docx；原型：`docs/prototype/01_广告主端.html` 等四份。

## 关于原型的一条硬提醒

四份 HTML 是**同一套单页应用的四个角色入口**：代码完全相同，只有 `ST.role = 0/1/2/3` 一行不同，并通过同一个 localStorage key 共享状态。
**原型里的"四端切换"是演示机制，不是权限控制。** 真实系统必须四端独立 + 服务端鉴权，任何"照抄原型把角色存前端"的做法一律打回。

> 项目定位：**投放侧 + 变现侧 + 平台侧 + 终端侧**四条主线闭环，核心难点是合约与竞价的流量边界、幂等去重与分账快照。任何"只做 CRUD 界面"的倾向都被本合集禁止。
