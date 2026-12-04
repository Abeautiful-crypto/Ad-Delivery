# Ad-Delivery · 广告投放与程序化变现系统

覆盖「投放侧 + 变现侧 + 平台侧 + 终端侧」四条主线的广告系统：广告主端 / 媒体端 / 管理后台 / C 端触点，共用一套竞价与账务底座。

**核心链路**：计划 → 单元 → 创意 → 审核 → 广告位与底价 → 六步竞价 → 曝光/点击/转化 → 幂等扣费 → 分账快照 → 结算对账。
**核心难点**：合约与竞价的流量边界、幂等去重与分账快照、四端权限隔离。

## 技术栈

| 层 | 选型 |
|---|---|
| 后端 | Go 1.22 + Gin + GORM（单体后端，竞价引擎同进程内存计算） |
| 存储 | MySQL 8.0（真相源）/ Redis 7.2（原子计数与幂等）/ Kafka 3.7（事件流）/ MinIO（素材） |
| 前端 | Vue 3 + TypeScript + Vite + Element Plus（admin / advertiser / media / consumer） |
| 交付 | Docker Compose 一键起栈；覆盖率门槛 60% |

## 怎么开始

**先读 [`AGENTS.md`](AGENTS.md)**，它包含开工前三件事、五条红线与规则地图。

```bash
python .agent/scripts/feature_gate.py --list      # 看 36 个功能点与当前状态
```

## 目录

```
.agent/        # AI 开发约束（总索引见 .agent/README.md）
docs/          # 需求分析、项目开发计划、四端原型、二期清单
```

## 基线

10 周 / 50 人日 / 6 阶段 / 36 个 WBS / 37 条 FR / 16 条 BR / 15 条 AC / 6 项质量门禁。
计划约束见 [`.agent/general/dev-plan.md`](.agent/general/dev-plan.md)。
