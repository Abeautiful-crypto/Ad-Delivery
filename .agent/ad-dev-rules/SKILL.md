---
name: ad-dev-rules
description: 广告投放与程序化变现系统 AI 开发约束规则（按 general/backend/frontend/workflow 分文件夹存放）。当进行本项目的功能开发、写代码、加测试、跑闸门、提测、提交代码、复盘排期时加载，约束代码规范、竞价与账务铁律、四端权限、验收标准、开发计划与 Git 提交。触发词：开发 / 实现 / 写代码 / 加功能 / 竞价 / 合约 / 扣费 / 审核 / 提测 / 提交 / 排期 / 延期 / 砍需求。
---

# 广告投放与程序化变现系统 AI 开发约束规则（加载入口）

本 Skill 封装本项目的 AI 辅助开发约束。**任何一次写代码 / 加测试 / 提交前，先读 `.agent/README.md`（总索引），再按本次改动类型跳到对应文件夹下的文件。**

## 一、按改动类型加载

| 本次要做什么 | 先读这些 |
|---|---|
| 任何任务开始前 | `general/principles.md`（两条顺序、闭环、问题沉淀）+ `general/dev-plan.md`（当前阶段与出口） |
| 写后端 / 加接口 / 动状态机 | `backend/constraints.md`（12 条铁律）→ `backend/tech-stack.md`（存储边界） |
| 写竞价 / 改比价 / 调定向 | `backend/bidding-engine.md`（纯函数、六步、eCPM、淘汰原因）+ `backend/constraints.md` 铁律 3、4 |
| 写前端页面 / 组件 | `frontend/code-style.md` + `frontend/ui-style.md` |
| 涉及角色 / 权限 / 登录 | `frontend/permission.md`（三条硬边界）+ `backend/constraints.md` 铁律 9、10 |
| 领任务 / 确认前置 | `workflow/feature-points.md` + `workflow/features.json` |
| 写完要验证 | `general/feature-gate.md` → 跑 `python .agent/scripts/feature_gate.py --feature <ID>` |
| 提交前 | `general/acceptance.md`（15 条 AC）+ `general/git-convention.md` |
| 排期 / 延期 / 砍需求 | `general/dev-plan.md §4、§6、§7` |
| 遇到任何问题 | `general/issue-log.md`（先写再修，顶部有 P1–P12 预防坑） |

## 二、五条最容易被忽略的硬规则

1. **合约先于竞价，幂等先于扣费**——两条顺序颠倒就是业务错误，不是性能问题。
2. **合约计数必须 Redis Lua 原子递增**，Go 里"先读后写"在并发下必然超量。
3. **金额只有 `DECIMAL(18,4)`**，出现 `float64` 即打回。
4. **权限只从 JWT claim 读**，请求体里的角色、`user_id` 一律忽略；前端不显示按钮不算权限。
5. **没有 `gate-records/<ID>.json` 里的 `PASS`，就等于没做**——口头"测过了"不算。

## 三、执行纪律（每次开发任务开始前）

1. 读 `.agent/README.md` → 确认本次改动类型（后端 / 前端 / 竞价 / 账务 / 权限 / 通用）。
2. 打开 `workflow/feature-points.md`，确认要做的功能点 ID、WBS 编号、前置是否全部 PASS。
3. 确认本次改动对应的 **FR 编号 + 状态机迁移 + 流量/账务语义**（答不上来就不做）。
4. 写代码 → **立即跑闸门** `python .agent/scripts/feature_gate.py --feature <ID>`；`PASS` 之前不碰下一个功能点。
5. 闸门失败：先追加 `general/issue-log.md`，再修，修完重跑；**禁止改断言换绿灯**。
6. 提交前过 `general/acceptance.md` 通用门槛；feat/fix 按 `general/git-convention.md` 带类型/版本号/编号。

## 四、需求与计划锚点

- 需求：`docs/北京云合生科技广告投放与程序化变现_需求分析文档_含术语表_已更新.docx`（37 FR / 16 BR / 15 AC）
- 计划：`docs/北京云合生科技广告投放与程序化变现_项目开发计划.docx`（10 周 / 50 人日 / 6 阶段 / 36 WBS / 6 门禁）
- 原型：`docs/prototype/01_广告主端.html`、`02_媒体端.html`、`03_管理后台.html`、`04_C端用户.html`

> **原型边界提醒**：四份 HTML 是同一套 SPA 的四个角色入口，只差 `ST.role = 0/1/2/3` 一行，共享同一个 localStorage key。里面的"角色切换"是演示机制，**不是权限控制**。真实系统必须四端独立 + 服务端鉴权。

> 项目定位：**投放侧 + 变现侧 + 平台侧 + 终端侧**四条主线闭环。核心难点是合约与竞价的流量边界、幂等去重与分账快照。任何"只做 CRUD 界面"的倾向都被本合集禁止。
