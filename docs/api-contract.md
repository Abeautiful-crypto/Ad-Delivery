# 接口契约（P0 · F0.3）

> **功能点**：F0.3 接口契约与 OpenAPI 编写（WBS T03）
> **机器可读版本**：`docs/openapi.yaml`（OpenAPI 3.0.3）
> **错误码基线**：`.agent/backend/constraints.md §5`
> **权限基线**：`.agent/frontend/permission.md`；角色只从 JWT claim 读，请求体/query 里的角色一律忽略。

---

## 一、通用约定

| 项 | 约定 |
|---|---|
| Base URL | `/api/v1` |
| 认证 | `Authorization: Bearer <JWT>`（B 端三端）；C 端 open 接口用 `X-App-Key` |
| 内容类型 | `application/json; charset=utf-8` |
| 金额 | 一律字符串化的十进制（如 `"100.0000"`），后端 `DECIMAL(18,4)`；**禁止用 JSON number 传金额** |
| 时间 | RFC3339 / UTC，毫秒精度 |
| 请求追踪 | 每个请求生成 `request_id`，透传日志与 Kafka 消息头；响应原样返回 |
| 幂等 | 事件类按 `request_id + event_type` 去重；充值/结算支持 `Idempotency-Key` 头 |
| 分页 | `page`（从 1 开始）、`page_size`（默认 20，上限 100） |

### 1.1 统一响应结构

```json
{
  "code": "OK",
  "message": "success",
  "data": {},
  "request_id": "5f2c1e9a-..."
}
```

### 1.2 错误码（与 `backend/constraints.md §5` 一致）

| HTTP | code | 场景 |
|---|---|---|
| 400 | `INVALID_ARGUMENT` | 参数校验失败 |
| 401 | `UNAUTHORIZED` | 未登录 / token 失效 |
| 403 | `FORBIDDEN` | 角色不匹配（响应声明未做数据改动） |
| 404 | `NOT_FOUND` | 资源不存在或不属于当前用户（不用 403 暴露他人资源） |
| 409 | `ILLEGAL_TRANSITION` | 状态机非法迁移 |
| 409 | `INSUFFICIENT_BALANCE` | 余额不足 |
| 409 | `CONTRACT_EXHAUSTED` | 合约已超量 |
| 500 | `INTERNAL` | 内部错误（不泄露堆栈） |

### 1.3 四端分组与权限边界

| 分组 | 前缀 | 允许角色 | 明确禁止 |
|---|---|---|---|
| Auth | `/auth` | 公开 / 已登录 | — |
| Advertiser | `/advertiser` | `ADVERTISER` | 确认合约、创建广告位 |
| Media | `/media` | `MEDIA` | 创建计划、发起合约 |
| Admin | `/admin` | `ADMIN` | **发起合约（无此接口）** |
| Open | `/open` | 无 JWT，`X-App-Key` | 访问任何 B 端管理接口 |

---

## 二、14 个核心接口

| # | 方法 | 路径 | 角色 | 用途 | 对应 FR / AC |
|---|---|---|---|---|---|
| 1 | POST | `/api/v1/auth/login` | 公开 | 登录，签发含角色 claim 的 JWT | AC-12 |
| 2 | GET | `/api/v1/auth/me` | 已登录 | 返回当前主体与角色（前端不得读 localStorage 判角色） | AC-12 |
| 3 | POST | `/api/v1/advertiser/accounts` | 公开/ADVERTISER | 广告主注册认证，状态=待审核 | FR-A01 / AC-01 |
| 4 | POST | `/api/v1/advertiser/accounts/{id}/recharge` | ADVERTISER | 充值，写充值流水 | FR-A02 / AC-01 |
| 5 | POST | `/api/v1/advertiser/campaigns` | ADVERTISER | 创建计划（预算/时段/目标） | FR-A04 / AC-02 |
| 6 | POST | `/api/v1/advertiser/units` | ADVERTISER | 创建单元（定向/出价/日限额） | FR-A05、A07、A08 / AC-02、AC-03 |
| 7 | POST | `/api/v1/advertiser/creatives` | ADVERTISER | 上传创意（素材/落地页），状态=待机审 | FR-A06 / AC-02 |
| 8 | POST | `/api/v1/advertiser/contracts` | ADVERTISER | 发起保量合约，状态=待媒体确认 | FR-A12 / AC-13 |
| 9 | POST | `/api/v1/advertiser/contracts/{id}/withdraw` | ADVERTISER | 媒体确认前撤回，状态→已撤回 | FR-A12 / AC-13 |
| 10 | POST | `/api/v1/media/slots` | MEDIA | 注册广告位（尺寸/底价/模式） | FR-M02、M04 / AC-06 |
| 11 | POST | `/api/v1/media/contracts/{id}/confirm` | MEDIA | 确认履约，待媒体确认→执行中，进入优先池 | FR-M08 / AC-13 |
| 12 | POST | `/api/v1/admin/audits/{creativeId}/decision` | ADMIN | 人工复核：通过→已上线 / 拒绝→已拒绝 | FR-P03 / AC-08 |
| 13 | POST | `/api/v1/open/bid` | Open | 竞价请求，返回赢家创意或公益兜底 | FR-M04、C05 / AC-14 |
| 14 | POST | `/api/v1/open/events` | Open | 曝光/点击/转化上报，幂等去重后扣费 | FR-C02~C04 / AC-11、AC-15 |

### 2.1 关键接口要点

#### #1 登录 `POST /auth/login`

```json
{ "username": "adv_demo", "password": "******" }
```

- 成功 `data`: `{ "token": "...", "role": "ADVERTISER", "subject_id": 1, "expires_in": 7200 }`
- token 由服务端签名，`role` 只存在 claim 中；**请求体里若带 `role` 被忽略**。

#### #2 当前主体 `GET /auth/me`

- 返回 `{ "subject_id": 1, "role": "ADVERTISER", "company": "..." }`
- 前端路由守卫以本接口为准，不读 localStorage。

#### #3 创建账户 `POST /advertiser/accounts`

- 请求：`{ "company": "云合生品牌旗舰店", "contact_phone": "138****0000" }`
- 响应：`data.account_status = "PENDING_REVIEW"`（待审核），`qual_status = "PENDING"`。
- 未审核账户创建计划返回 `403 FORBIDDEN`。

#### #4 充值 `POST /advertiser/accounts/{id}/recharge`

- 请求：`{ "amount": "100.0000", "channel": "MANUAL" }`（金额字符串）
- 服务端事务：更新 `advertiser.balance` + 插入 `recharge_record`（只增不改）。
- 幂等：支持 `Idempotency-Key` 头，重复请求返回首次结果。
- 余额不足创建计划 → `409 INSUFFICIENT_BALANCE`。

#### #6 创建单元 `POST /advertiser/units`

```json
{
  "campaign_id": 10,
  "name": "上海-女性-早晚高峰",
  "targeting": {
    "region": ["310000"],
    "time_slots": ["07:00-09:00", "17:00-19:00"],
    "audience": ["new_user"],
    "interest": ["beauty"],
    "device": ["ios", "android"],
    "network": ["wifi", "4g"]
  },
  "bid_type": "CPC",
  "bid": "1.5000",
  "daily_cap": "500.0000"
}
```

- 校验：`bid_type ∈ {CPM, CPC, oCPX}`；`daily_cap > 0`。
- 六维定向可组合（AND 语义），任一不匹配在竞价的定向步骤淘汰。

#### #8 / #9 合约

- 发起：`{ "campaign_id": 10, "media_id": 3, "lock_count": 1000 }` → `status = "PENDING_MEDIA"`。
- 撤回：仅 `PENDING_MEDIA` 可撤回 → `status = "WITHDRAWN"`（已撤回）；**不物理删除**，保留审计。
- 平台端**没有**创建合约接口（铁律 9）。

#### #11 媒体确认 `POST /media/contracts/{id}/confirm`

- `PENDING_MEDIA → RUNNING`（执行中），成功后该计划进入优先流量池。
- 非法状态（如已撤回）→ `409 ILLEGAL_TRANSITION`。

#### #12 人工复核 `POST /admin/audits/{creativeId}/decision`

```json
{ "decision": "APPROVE", "reason": "" }
```

- `APPROVE` → `已上线`；`REJECT` → `已拒绝`（`reason` 必填）。
- 每次迁移写 `audit_timeline`（from/to/操作人/原因/时间）。
- 驳回后修改重提必须回到 `待机审`（铁律 8）。

#### #13 竞价 `POST /open/bid`

```json
{
  "request_id": "5f2c1e9a-...",
  "slot_id": 7,
  "context": { "region": "310000", "device": "ios", "network": "wifi", "interest": "beauty", "hour": 8 }
}
```

- 六步链路：定向 → 底价 → eCPM 比价 → 选赢家 → 回传创意 → 曝光扣费（异步）。
- 响应 `data`：`{ "winner": {...} | null, "fallback": true, "candidates": [{"unit_id":1,"ecpm":"8.5000","eliminate_reason":"BELOW_FLOOR"}] }`
- 无赢家 → `fallback=true` 展示公益广告，**不扣费**；每个落选必须有枚举内原因。

#### #14 事件上报 `POST /open/events`

```json
{
  "request_id": "5f2c1e9a-...",
  "event_type": "impression",
  "occurred_at": 1764720000000,
  "payload": { "creative_id": 12, "advertiser_id": 1, "media_id": 3 }
}
```

- `event_type ∈ {impression, click, conversion}`；缺 `request_id` → `400 INVALID_ARGUMENT`。
- 先按 `request_id + event_type` 去重（Redis SETNX + `consumption` 唯一索引双保险），再扣费。
- 重复上报返回 `202` 且 `data.duplicated=true`，不产生第二条流水。

---

## 三、扩展接口（不在核心 14 之列，供后续功能点实现）

| 方法 | 路径 | 角色 | 用途 | 功能点 |
|---|---|---|---|---|
| GET | `/api/v1/admin/audits/pending` | ADMIN | 待审列表 | F2.6 |
| GET | `/api/v1/admin/contracts` | ADMIN | 合约监督列表（只读） | F3.6 |
| POST | `/api/v1/admin/contracts/{id}/pause` | ADMIN | 暂停合约 | F3.6 |
| POST | `/api/v1/admin/contracts/{id}/resume` | ADMIN | 恢复合约 | F3.6 |
| GET | `/api/v1/advertiser/dashboard` | ADVERTISER | 消费/曝光/点击/转化/ROI | F4.3 |
| GET | `/api/v1/advertiser/diagnosis` | ADVERTISER | 投放诊断（淘汰原因分组） | F4.4 |
| GET | `/api/v1/media/settlements` | MEDIA | 结算单列表 | F4.2 |
| POST | `/api/v1/admin/settlements/generate` | ADMIN | 生成结算单（幂等） | F4.2 |
| POST | `/api/v1/media/slots/{id}/test` | MEDIA | 流量测试 | F3.1 |
| GET | `/api/v1/admin/reports/overview` | ADMIN | 平台总览与多维下钻 | F4.3 |
| GET | `/api/v1/open/slots/{id}` | Open | 广告位配置（底价/模式/尺寸） | F3.1 |

---

## 四、与 OpenAPI 的对应

- 14 个核心接口在 `docs/openapi.yaml` 的 `paths` 中逐一列出，`operationId` 以 `authLogin`、`authMe`、… 命名。
- 统一响应由 `components.schemas.Envelope` 定义；错误响应复用 `components.responses`。
- 金额字段在 schema 中统一 `type: string` + `format: decimal`（`pattern: '^-?\d+(\.\d{1,4})?$'`）。
- 安全方案：`bearerAuth`（B 端三端）+ `appKeyAuth`（Open）。
