# AGENTS.md · 广告投放与程序化变现系统

> 本文件是 AI 协作的**唯一入口**。开工前先读完本节，再按 `.agent/README.md` 的索引加载对应约束。
> 规则不是建议，是**交付的判定标准**：没有闸门证据的"完成"不算完成。

## 项目是什么

北京云合生科技的广告投放与程序化变现系统，四条主线闭环：

| 端 | 定位 | 核心职责 | 明确不做 |
|---|---|---|---|
| 广告主端 | B 端 · 投放方 | 账户/资质/充值、计划/单元/创意、定向出价、看板、发起与撤回合约 | 不确认合约 |
| 媒体端 | B 端 · 流量方 | SDK 接入、广告位与底价、流量测试、收益结算、确认履约 | 不创建计划、不发起合约 |
| 管理后台 | 平台侧 | 账户/资质/素材审核、竞价配置、合约监督、财务对账、报表、风控 | **不发起合约** |
| C 端 | 终端 | 四类触点展示、曝光/点击/转化回传 | 不感知竞价、不参与计费 |

技术栈：**Go 1.22 + Gin + GORM** 单体后端 + 独立竞价引擎（内存计算 + Redis Lua 原子计数）+ **Kafka 3.7** 事件流 + **MySQL 8 / Redis 7.2 / MinIO**；前端 **Vue 3 + TS + Element Plus** 四个应用。

## 开工前必做三件事

1. 读 `.agent/README.md`（总索引）→ 按本次改动类型选文件。
2. 打开 `workflow/feature-points.md`，确认要做的功能点 ID 与前置是否全部 PASS。
3. 确认本次改动对应哪条 **FR + 状态机迁移 + 流量/账务语义**。答不上来，说明这活不该做。

## 五条不可协商的红线

| # | 红线 | 违反的后果 |
|---|---|---|
| 1 | **合约先于竞价**：只有 `执行中` 且未达量的合约进优先池 | 合约欠量或重复占用流量（AC-13 直接失败） |
| 2 | **幂等先于扣费**：先按 `request_id + 事件类型` 去重，再写流水 | 重复扣费，账对不上（AC-15 直接失败） |
| 3 | **合约计数用 Redis Lua 原子递增** | 并发下超量占用，事后无法修 |
| 4 | **金额只有 `DECIMAL(18,4)`** | 浮点累加产生误差，对账必然失败 |
| 5 | **权限只从 JWT claim 读** | 前端隐藏按钮 ≠ 安全，一条 curl 就击穿 |

## 工作方式

```bash
# 1. 看清单与当前状态
python .agent/scripts/feature_gate.py --list

# 2. 开发前确认将执行什么检查
python .agent/scripts/feature_gate.py --feature F3.5 --dry-run

# 3. 写完立刻跑闸门（PASS 才能进下一个）
python .agent/scripts/feature_gate.py --feature F3.5
```

- 一次只做一个功能点，`PASS` 之前不碰下一个。
- 闸门失败 → 先写 `general/issue-log.md` → 再修 → 重跑。**禁止改断言、注释测试、改脚本阈值换绿灯**。
- 任何延期、加需求、砍功能、换选型，走 `general/dev-plan.md §7` 变更流程，禁止静默处理。

## 规则地图

```
.agent/
├── README.md                  # 总索引（先读这个）
├── general/
│   ├── principles.md          # 总纲：两条顺序、闭环、问题沉淀
│   ├── dev-plan.md            # ★ 开发计划约束：基线/出口/追溯/检查点/可砍与红线/变更
│   ├── feature-gate.md        # 逐功能点闸门（S1–S5、证据、失败处理）
│   ├── unit-test.md           # 模块单测清单、必测不变量、覆盖率 60%
│   ├── acceptance.md          # 15 条 AC 断言 + 提交门槛
│   ├── git-convention.md      # [类型] [版本号] [编号] 描述
│   └── issue-log.md           # 问题沉淀 + P1–P12 预防坑
├── backend/
│   ├── constraints.md         # Go 工程结构 + 12 条铁律 + 状态机 + 错误码
│   ├── tech-stack.md          # MySQL/Redis/Kafka/MinIO 边界（含 Lua 脚本）
│   └── bidding-engine.md      # 竞价纯函数、六步链路、eCPM、淘汰原因
├── frontend/
│   ├── code-style.md          # Vue3+TS 目录、金额字符串、类型契约
│   ├── ui-style.md            # 深绿 #087d62、高密度表格、状态徽章
│   └── permission.md          # 四端映射、三条硬边界、路由守卫
├── workflow/
│   ├── features.json          # 36 个功能点（机器可读）
│   ├── feature-points.md      # 阶段划分与四向追溯（人读）
│   ├── progress.md            # 状态 + 周检查点
│   └── gate-records/          # 闸门证据（唯一有效凭据）
├── scripts/feature_gate.py    # 闸门执行器
└── ad-dev-rules/SKILL.md      # Skill 加载入口
```

## 需求与计划锚点

- 需求：`docs/北京云合生科技广告投放与程序化变现_需求分析文档_含术语表_已更新.docx`
- 计划：`docs/北京云合生科技广告投放与程序化变现_项目开发计划.docx`
- 原型：`docs/prototype/01_广告主端.html` 等四份

> 原型里 `ST.role = 0/1/2/3` 的切换是演示机制，不是权限控制。照抄原型把角色存前端，一律打回。
