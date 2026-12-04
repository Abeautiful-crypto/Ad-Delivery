# 10 · 前端代码规范

> 当写页面、写组件、改交互、处理数据时遵循本文件。视觉风格见 `frontend/ui-style.md`，角色权限见 `frontend/permission.md`，后端接口契约见 `backend/constraints.md`。

## 1. 技术栈与目录

Vue 3.4 + TypeScript 5.4 + Vite 5.2 + Element Plus 2.7 + Pinia 2.1。**四个独立应用**，不是四个路由：

```
web/
  admin/         # 管理后台（平台侧）
  advertiser/    # 广告主端
  media/         # 媒体端
  consumer/      # C 端触点预览（H5）
  shared/        # 四端共用：类型、api 客户端、money 工具、常量枚举
```

每个应用内部：

```
src/
  api/           # 接口封装（统一错误处理、401/403 透传）
  components/    # 纯展示组件（无业务状态）
  views/         # 页面
  stores/        # Pinia store（单一真相源）
  router/        # 路由 + 守卫（见 permission.md）
  utils/         # money、format、validate
  styles/        # 设计变量（见 ui-style.md）
```

- `shared/` 里的类型**必须由 OpenAPI 生成或手写后与后端对齐**，禁止各自定义一份 `interface Campaign`。
- 四端不共享 store 实例，只共享类型与工具函数。

## 2. 命名规范

| 对象 | 规范 | 示例 |
|---|---|---|
| 组件文件 | `PascalCase.vue` | `CampaignTable.vue` |
| 组合式函数 | `useXxx.ts` | `useBidDiagnosis.ts` |
| 工具函数 | `camelCase` | `formatYuan` |
| 常量 / 枚举 | `SCREAMING_SNAKE` 或 `as const` 对象 | `AUDIT_STATUS` |
| CSS 类 | `kebab-case`，带组件前缀 | `.campaign-table__row` |

- 状态值、角色、计费类型一律用**常量枚举**，禁止魔法字符串散落各处（`BID_TYPE.CPC` 而非 `"CPC"`）。
- 枚举值必须与后端常量**逐字一致**（大小写、下划线），这是最容易出错的地方。

## 3. 状态管理（单一真相源）

- 全局业务状态（当前用户与角色、账户余额、当前计划上下文）放 Pinia，**禁止在多个组件里各自 `ref` 一份再手动同步**。
- 派生数据（如"可投放的单元列表"）用 `computed` 计算，不单独存一份。
- **禁止把角色存 localStorage 并据此判定权限**——角色从 `/auth/me` 或 JWT 解析后放内存 store，刷新时重新拉取。
- 角色切换（重新登录）必须 `resetAll()` 清空上一角色的所有 store，避免串数据。

## 4. 金额与数值（与后端 `DECIMAL(18,4)` 对齐）

后端传来的是**字符串**（`"1234.5000"`），不是 number：

```ts
// utils/money.ts
export function formatYuan(v: string | null): string   // "1234.5000" → "¥1,234.50"
export function toCents(v: string): bigint             // 需要整数运算时用 bigint
```

**硬规则**：

1. **禁止** `parseFloat(amount)` 后参与算术——精度会丢，账对不上。
2. 需要计算（求和、算 ROI、算差额）时用 `decimal.js` 或 `bigint`，最后再格式化展示。
3. 输入金额时校验为最多 4 位小数，提交时**原样传字符串**，不要 `Number()` 转换。
4. 展示保留 2 位小数（分），存储与传输保留 4 位。
5. 百分比（分成比例、CTR）用 `0.7000` 表示 70%，展示时 `×100` 并加 `%`，**不要在传输层就乘 100**。

## 5. 类型与接口契约

- 所有 API 调用必须有返回类型，禁止 `any`（`unknown` + 类型守卫可以）。
- `tsconfig` 开 `strict: true`，提交前 `tsc --noEmit` 必须通过。
- 接口字段变更必须同步 `shared/types/`，并检查四端是否都要改。
- 后端返回 `code/message/data/request_id` 统一结构，`api/client.ts` 统一解包与错误提示，**不要在页面里重复写 `if (res.code !== 0)`**。

## 6. 禁止项（违反即打回）

- 禁止 `parseFloat` / `Number()` 处理金额后做算术。
- 禁止把角色、权限、用户 ID 存在 localStorage 并作为权限依据。
- 禁止在业务代码里写死接口地址、密钥、AppKey（走环境变量）。
- 禁止用 `v-html` 渲染用户可控内容（XSS）；富文本必须过白名单清洗。
- 禁止 `alert` 满天飞做反馈；统一用 `ElMessage` / 内联提示（见 `ui-style.md`）。
- 禁止一次提交混多个不相关页面的改动（与 `general/git-convention.md` 呼应）。
- 禁止前端"顺手过滤"数据充当权限——列表过滤必须在服务端做。

## 7. 前端一页速查

1. 金额是字符串 → 只格式化或 `decimal` 运算，没有 `parseFloat`？
2. 全局状态单一来源？角色从服务端拿，没存 localStorage 当权限？
3. 类型与后端枚举逐字一致？`tsc --noEmit` 通过？
4. 写操作过路由守卫了吗？越权时后端也会拒吗？
5. 反馈用 `ElMessage`，没用裸 `alert`？没用 `v-html` 拼用户输入？
