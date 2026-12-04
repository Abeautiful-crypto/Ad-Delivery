# 问题沉淀 · AI 自主学习库（dev-log）

> **定位（重要）**：本文件是 AI 的**自主学习经验库**，不是一次性记录。它的目的是让 AI **跨会话持续积累**——
> 把每次踩过的坑、根因、解决方式、是否上升为约束沉淀下来，**下次遇到同类问题先检索本库复用经验**，而不是从零排查。
> 每条问题务必打**分类标签**（如 `#幂等 #合约计数 #账务 #越权 #事件流 #并发`），便于检索。
> **机制**：开发中遇到的任何 bug、竞态、设计冲突、需求歧义，**先写本条再动手修**；修完回填"解决"与"是否上升为约束"。
> 规则详见 `general/principles.md` 第 3 节。

---

## 预置：已识别的预防性坑（开发时对照规避）

| # | 坑 | 典型错误写法 | 防御（已写入哪条约束） |
|---|---|---|---|
| P1 | **合约超量占用** | Go 里 `get → +1 → set`，并发下两个请求都读到 99 | `backend/constraints.md` 铁律 3：Redis Lua 原子递增，禁止先读后写 |
| P2 | **确认前就占流量** | 合约一创建就进优先池，`status` 判断被跳过 | 铁律 4：只有 `执行中` 才进优先池；AC-13 断言 |
| P3 | **重复扣费** | 收到曝光直接写 `consumption` | 铁律 5：先 `SETNX` 去重 + MySQL 唯一索引兜底 |
| P4 | **去重键漏掉事件类型** | 只按 `request_id` 去重，点击把曝光吞掉 | 铁律 5：键 = `request_id + 事件类型`，三条流独立 |
| P5 | **分账比例未快照** | 结算时再查当前比例，历史账被改写 | 铁律 6：扣费瞬间把 `share_ratio` 写进流水 |
| P6 | **金额用了 float** | `amount float64`，累加 1000 次后对不上账 | 铁律 1：`DECIMAL(18,4)` + `shopspring/decimal` |
| P7 | **底价只取一边** | 只比平台底价，或只比广告位底价 | 铁律 7：`max(平台底价, 广告位底价)` |
| P8 | **驳回后沿用上次结论** | 创意改完直接回「已上线」 | 铁律 8：重提必须回到「待机审」重走全流程 |
| P9 | **权限只做前端隐藏** | 广告主页面不显示"确认合约"按钮，但接口能调 | 铁律 10：服务端 RBAC，前端角色标识一律忽略 |
| P10 | **平台能发起合约** | 管理端加了"新建合约"接口 | 铁律 9：平台只监督/暂停/恢复，无创建入口 |
| P11 | **结算单重复生成** | 定时任务重跑产出第二张结算单 | 铁律 11：`UNIQUE(media_id, period)` |
| P12 | **事件乱序导致扣费错** | Kafka 消费未按 `request_id` 分区 | `backend/tech-stack.md §3`：分区键用 `request_id` |

> 前端专属防御：金额浮点（`frontend/code-style.md` §4）、状态多副本（§3）、越权渲染（`frontend/permission.md`）。

---

## 开发问题记录（模板）

### [YYYY-MM-DD] 问题简述
- 分类标签：（#幂等 #合约计数 #账务 #越权 #事件流 #并发）
- 现象：
- 复现步骤：
- 根因：
- 解决：
- 是否上升为约束：是 / 否（若"是"，摘一句补进 `backend/constraints.md` 铁律表 / `backend/bidding-engine.md` / `frontend/permission.md`）
- 关联需求：FR-xxx / BR-xx / AC-xx

---

## —— 以下为实际开发中追加的问题（按时间倒序）——

<!-- 新条目追加在这里，最新在最上面 -->

### [2026-12-04] 创意图片上传后消失、C 端只显示模板图
- 分类标签：#素材 #同步 #存储 #易错点
- 现象：广告主端给创意上传图片，弹窗里能预览；保存后刷新，图片没了；C 端广告位显示的是内置 SVG 模板图（「春日焕新」那张），不是用户上传的图。
- 复现步骤：编辑创意 → 选图 → 提交 → F5 刷新 → 预览图消失；`SELECT object_key, image_url FROM creative` 两列都是 NULL。
- 根因：同步层只传了 `name/unit/size/url/material/status`，`image` 是 base64 data URL，被有意丢弃（表设计是 object_key 不存二进制），但又没实现上传链路 —— 结果是「前端有、后端没有」，刷新即丢。
- 解决：
  1. 新增 `POST /api/v1/advertiser/assets`：接收 data URL，按 sha256 前 8 字节命名落盘 `data/uploads/<hash>.<ext>`，返回 `object_key` 与公开 URL；限制 png/jpeg/webp/gif 且 ≤5MB。
  2. 新增 `GET /api/v1/open/assets/:key`：key 用 `^[a-f0-9]{16}\.(png|jpg|webp|gif)$` 白名单校验，杜绝目录穿越（实测 `..%2f..%2fetc%2fpasswd`、非法名、不存在的 key 均 404）。
  3. `SyncCreative` 增加 `object_key`/`image_url`，同步与 `/open/feed` 全链路带回；前端创意表单改为「先上传拿 key 再提交」，C 端 `imgFor()` 优先用 `image_url`。
  4. `data/` 加入 `.gitignore`，运行时素材不入库。
- 是否上升为约束：是 — 任何「用户上传的二进制」必须先落对象存储并只保存 key；禁止把 data URL 塞进业务字段或同步 payload，否则必然出现「页面有、刷新没」。
- 关联需求：FR-A06 / FR-P03 / FR-C01 / FR-C05


### [2026-12-04] 注册的广告位「消失」、C 端无广告
- 分类标签：#同步 #数据丢失 #存储 #易错点
- 现象：① 媒体端新注册并审核通过的广告位，刷新后列表里少了；② 广告主端已有投放中的计划，库里被置为 `deleted_at`；③ 广告位、审核状态都正常，C 端仍只显示公益兜底，提示「无已上线创意、素材尺寸与广告位不符 等3项」。
- 复现步骤：A 端（localStorage 有 3 条）提交 → push；B 端（localStorage 只有 1 条）也提交 → push；回到 A 端刷新，广告位/计划少了一批。
- 根因：
  1. **整份同步 + 差集软删 = 互相删除**。`PushAdvertiser/PushMedia` 里用「payload 里没有的 client_id 就软删」实现删除语义，但 payload 是单端视角：换浏览器、清缓存、pull 未完成就提交，都会让一端用不完整的本地状态删掉其他端建的数据。实测 `CP-SYNC-1`、`SL-MX8QEUCY-IM1` 就是这样被软删的。
  2. **创意挂错单元**。原型新建创意时「所属单元」默认 `ST.units[0]`，用户连建 3 条创意都没改，全挂到「克鲁鲁（开屏）」单元；结果信息流单元「团子」、Banner 单元「美女」都没有已上线创意，Banner/信息流广告位只能走公益兜底。这不是页面渲染 bug，是数据本身不成立。
- 解决：
  1. 移除同步里的自动软删（保留函数并注释），删除必须走显式 DELETE 接口；同步只做 upsert。回归脚本验证「新增广告位后原有广告位仍在」。
  2. 修正演示数据：按尺寸把创意挂回匹配单元（美图 1080×1920→克鲁鲁、粉毛 750×360→团子、甘雨 640×100→美女），修掉双重编码的 `640 Ã— 100`，并补齐开屏/信息流/激励视频三个标准广告位。
  3. 新增 `scripts/e2e_slot_visibility_test.js`：校验拉取到全部广告位、新增后不丢、C 端开屏/信息流/Banner 分别命中 美图/粉毛/甘雨。
- 是否上升为约束：是 — ① 同步类接口禁止用「差集」推断删除，删除必须是显式动作；② 竞价/展示为空时先查数据是否自洽（创意是否挂在对应单元的对应尺寸上），再怀疑渲染。
- 关联需求：FR-M02 / FR-M04 / FR-A06 / FR-C01


### [2026-12-04] 接入充值/事件/合约时踩的三个坑
- 分类标签：#前端 #存储 #契约测试 #易错点
- 现象与根因：
  1. **合约确认不落库**：媒体端确认后 `contract.status` 仍是 `PENDING_CONFIRM`。根因是把「按 client_id 更新合约状态」的循环插进了 `PushAdmin` 而不是 `PushMedia`——`PushAdmin` 的 payload 里 `contracts` 恒为空，循环空转，接口还返回 `OK`，属于「静默无操作」。
  2. **改充值路径直接打挂契约测试**：把 `POST /advertiser/accounts/:id/recharge` 改成 `/accounts/recharge` 后 `TestRouter_Groups` FAIL。路由清单是接口契约的镜像，不能为了让实现舒服就改路径。
  3. **C 端竞价全部淘汰**：`/open/feed` 只返回显式设置过的定向维度（如只有 `region`），原型 `eligibility` 里 `target.interest !== '不限'` 对 `undefined` 恒为真，被判「定向不匹配」。表现为「数据都拉到了但广告不出现」。
- 解决：
  1. 把循环移到 `PushMedia` 事务内，并用 e2e 断言数据库状态而非页面状态。
  2. 恢复原路径，改由 `:id != subjectID` 返回 403 实现「不能给他人充值」。
  3. 前端 `API_TARGET_DEFAULT()` 把缺失维度补成「不限」，并对齐 `start/end` 默认值。
- 是否上升为约束：是 — ①「按业务键更新」的代码必须放在对应角色的同步函数里，写完要用数据库状态验证，不能只看 HTTP 200；② 路由是契约，实现需要改路径时先看契约测试；③ 局部字段映射缺失会被 `!==` 放大成整体失败，跨层传结构体时补齐默认值。
- 关联需求：FR-A11 / FR-C02~C04 / FR-P06 / AC-13


### [2026-12-04] 原型提交动作接真实后端：为什么选「整份状态同步」而不是逐条 REST
- 分类标签：#前端 #存储 #架构决策 #跨端一致
- 现象：原型页面里创建计划/单元/创意/广告位全部只改 localStorage，MySQL 里查不到；用户要求「提交动作调用真实接口」。
- 复现步骤：浏览器新建计划 → `SELECT * FROM campaign` 无新增行。
- 根因：原型 3000+ 行业务逻辑（状态机、竞价、财务、审核）都在前端，数据模型是整份 `ST`；若逐条改成 REST，需要把全部逻辑搬到后端，等于重写系统。
- 解决：
  1. 后端新增 `GET/PUT /api/v1/{advertiser|media|admin}/sync`，接收整份状态，用 `client_id` 唯一键做幂等 upsert，并用「不在 payload 集合内即软删」实现删除同步。
  2. 前端在唯一收口 `finish()` 里挂 `apiPushQueued()`（所有写操作最终都走 finish），启动时 `apiBoot()` 先拉库、与本地演示数据合并后回写，避免覆盖用户已有数据。
  3. 状态枚举双向映射（已认证⇄NORMAL、已上线⇄LIVE、已通过⇄ACTIVE），不让中文进库。
  4. 迁移 `004_client_sync` 增加 `client_id` 与原型侧投放字段（touch/start_hour/end_hour/goal/active）。
- 是否上升为约束：是 — 演示型前端接真实后端时，优先在「统一收口函数」处做整份同步，而不是逐个表单改造；同步必须幂等（业务键）且带删除语义，否则库会变成只增不减的垃圾桶。
- 关联需求：FR-A04/A05/A06 / FR-M02/M04 / FR-P03

### [2026-12-04] media_demo 的 subject_id 与 media 表主键不一致，导致广告位外键与跨端审核错位
- 分类标签：#存储 #外键 #跨端一致
- 现象：媒体端注册广告位落库失败/写错行；后台审核通过后媒体端仍显示「待审核」。
- 复现步骤：media_demo 登录（subject_id=2）→ 注册广告位 → `media_slot.media_id=2`，而 `media` 表只有 id=1；后台 `PullAdmin` 取到的媒体是 id=1。
- 根因：演示账号的 subject_id 被直接当业务主键用，但两个演示身份（广告主/媒体）都只有一条实体行；媒体被错设为 2。
- 解决：`media_demo` 的 subject_id 统一为 1（演示环境只有一个媒体实体），并在 `demoAccounts` 注释说明「subject_id 直接作为 advertiser.id / media.id 参与外键，不能各自为政」。
- 是否上升为约束：是 — 演示身份 ID 必须与业务表主键对齐；否则一律用显式映射，禁止把登录 subject 直接当外键。
- 关联需求：FR-M02 / FR-P02


### [2026-12-04] 接入真实 MySQL 时，contract 领域对象与表结构对不上
- 分类标签：#存储 #schema #设计冲突
- 现象：为 `service.ContractStore` 写 MySQL 实现时发现 `contract` 表 `campaign_id BIGINT UNSIGNED NOT NULL` 且有外键，但领域对象 `Contract` 只有 `AdvertiserID/MediaID/SlotID/LockCount/Delivered/Status/Exhausted`，`Create` 也不接收计划 ID，无法在不伪造关联的前提下写入。
- 复现步骤：`go build ./...` 通过，但真实落库创建合约时必然撞 `fk_contract_campaign` 或写入错误的 campaign_id。
- 根因：表结构按「合约属于计划」设计，领域模型按「合约按广告位锁量」实现，两者建模颗粒度不一致；此前内存实现不校验外键，掩盖了冲突。
- 解决：`002_storage_align.up.sql` 把 `campaign_id` 改为可空（外键保留，NULL 不触发），并补 `advertiser_id/slot_id/exhausted` 与 `media_slot.width/height/waterfall_json/fallback_object_key`；MySQL 实现写入 NULL 并在注释里标明原因。后续若合约要挂计划，需同时改领域对象与 `Create` 签名，属功能变更。
- 是否上升为约束：是 — 新增持久化实现前必须先核对「表约束（NOT NULL/外键/CHECK）与领域对象字段集」，内存实现不校验约束，不能作为 schema 正确性的证据。
- 关联需求：F4.x 合约 / FR-A12 / AC-13

### [2026-12-03] 本地 MinIO 官方镜像不可拉取，P0 五容器健康未全部验证
- 分类标签：#环境 #部署
- 现象：`docker pull minio/minio:latest` 返回 `pull access denied`；`quay.io/minio/minio` 返回 401；`bitnami/minio` not found。当前环境仅有 `chrislusf/seaweedfs:latest`。
- 复现步骤：`docker pull minio/minio:latest`
- 根因：当前镜像源不代理 MinIO 官方镜像，属外部环境限制，非 compose 配置问题。
- 解决：compose 配置已通过 `docker compose config --quiet`；Kafka 镜像已成功拉取；MinIO 服务在干净环境（F5.5/G6）复演时验证。本地开发如需 S3 兼容存储，可用 `chrislusf/seaweedfs` 作为替代，但不改变 canonical compose 的 minio 服务定义。
- 是否上升为约束：否
- 关联需求：P0 出口④ / F0.5 / F5.5

### [2026-12-03] F1.5 闸门执行 npx 时报 WinError 2
- 分类标签：#闸门 #环境
- 现象：`python .agent/scripts/feature_gate.py --feature F1.5` 的 S5 命令 `npx vitest run guard` 返回 `执行异常：[WinError 2] 系统找不到指定的文件`，闸门 FAIL（证据 `.agent/workflow/gate-records/F1.5.json` 为 FAIL）。
- 复现步骤：在仓库根目录执行上述闸门命令；单独 `node ./node_modules/vitest/vitest.mjs run guard` 可正常通过（4 tests）。
- 根因：闸门脚本用 `shutil.which("npx")` 判定命令可用性，当前 shell 的 PATH 未暴露 `npx.cmd`（Node 运行时位于自定义目录）。
- 解决：已用临时 Go 启动器 `npx.exe` 置于临时 PATH（Python 3.14 禁止 `shell=False` 执行 `.cmd`），重跑闸门 PASS；features.json 命令与断言未改。
- 是否上升为约束：否（环境问题，非代码缺陷）
- 关联需求：F1.5 / 前端 Vitest 门禁

### [2026-12-03] 登录接口接入后 handler 包出现未使用 import
- 分类标签：#编译 #闸门
- 现象：`go vet ./...` 报 `internal/handler/auth.go: imported and not used: middleware`；重跑 F1.1 闸门 S4 FAIL。
- 复现步骤：在 auth.go 中导入 middleware（TokenService 字段实际定义在 router.go），执行 `go vet ./...`。
- 根因：TokenService 的 import 放在 router.go，auth.go 不需要该包，属于粗心复制。
- 解决：删除 auth.go 中未使用的 import，重跑 F1.1–F1.5 全部闸门，恢复 PASS 证据。
- 是否上升为约束：否
- 关联需求：F1.2 / P1 出口①

### [2026-12-03] F2.2 闸门因 unit_test.go 未使用 import 失败
- 分类标签：#编译 #闸门
- 现象：`go vet ./...` 报 `internal/service/unit_test.go: "context" imported and not used`；F2.2 S4 FAIL，F2.3 因前置 FAIL 连带 FAIL。
- 复现步骤：新增 unit_test.go 后执行 F2.2 闸门。
- 根因：测试文件模板复制了 context 导入但函数内未使用。
- 解决：删除未使用 import，重跑 F2.2 与 F2.3 闸门恢复 PASS。
- 是否上升为约束：否
- 关联需求：F2.2 / F2.3

### [2026-12-03] 人工复核可绕过机审直接从待机审上线
- 分类标签：#审核状态机 #越权流程
- 现象：`TestAudit_IllegalTransitionRejected` 期望 ErrIllegalTransition，实际返回 nil。
- 复现步骤：创意处于 PENDING_MACHINE 时直接调用 `HumanReview(approve=true)`。
- 根因：状态机允许 PENDING_MACHINE→LIVE（机审通过路径），人工复核复用了该迁移，导致可跳过机审。
- 解决：在 `HumanReview` 入口增加前置校验，只有 PENDING_MANUAL 才允许人工判定，否则返回 ErrIllegalTransition；重跑 F2.5 闸门。
- 是否上升为约束：是 — 补充 `backend/constraints.md` 铁律 8：人工复核只作用于待人工复核态，不得从待机审直接判定。
- 关联需求：F2.5 / FR-P03 / BR-08 / AC-08

### [2026-12-04] F3.1 闸门因 slot_test.go 未使用 import 失败
- 分类标签：#编译 #闸门
- 现象：`go vet` 报 `slot_test.go: imported and not used: decimal`，F3.1 S4 FAIL。
- 复现步骤：新增 slot_test.go 后执行 F3.1 闸门。
- 根因：测试通过 `mustDecimal` 间接使用 decimal 类型，未直接引用该包。
- 解决：删除未使用 import，重跑 F3.1 闸门恢复 PASS。
- 是否上升为约束：是 — 流程约束：每个新测试文件写入后，先本地 `go vet ./...` 再跑闸门，避免闸门证据被编译失败污染。
- 关联需求：F3.1

### [2026-12-04] F5.1 闸门因两个包无测试文件判负
- 分类标签：#测试覆盖 #闸门
- 现象：`go test ./...` 输出含 `[no test files]`（cmd/api、pkg/response），闸门按“0 个测试被命中”判 FAIL。
- 复现步骤：执行 F5.1 闸门（make coverage + go test -race ./...）。
- 根因：闸门把 no test files 视为测试缺失；pkg/response 与 cmd/api 此前没有测试文件。
- 解决：为 pkg/response 补充真实响应包单测（三例），为 cmd/api 补最小可执行性测试；重跑 F5.1 恢复 PASS。
- 是否上升为约束：是 — 流程约束：任何新增 Go 包必须至少携带一个 *_test.go，否则全量测试闸门必 FAIL。
- 关联需求：F5.1 / G2 覆盖率门禁

### [2026-12-04] F5.5 部署预检 DDL 步骤两次失败
- 分类标签：#部署 #闸门
- 现象：deploy_check.py 的临时 MySQL DDL 校验 tables=-1：第一次 mysqladmin ping 命中初始化临时实例；第二次 `mysql -uroot` 无密码被拒（ERROR 1045）。
- 复现步骤：python scripts/deploy_check.py。
- 根因：官方 mysql:8.0 镜像的 root 需要显式密码（-pcheck）；且 ping 探活不足以确认正式实例就绪。
- 解决：探活改为真实查询 `SELECT 1` 重试循环 + 全部 exec 携带 -pcheck；重跑 F5.5 恢复 PASS。
- 是否上升为约束：是 — 补充 `backend/constraints.md` 相关实践：容器化 MySQL 探活必须用真实查询而非 mysqladmin ping。
- 关联需求：F5.5 / P0 出口①

### [2026-12-04] 四端页面按钮点不动、右下角多余浮条、媒体准入绕过后台审核
- 分类标签：#前端 #原型 #跨端联动 #审核流程
- 现象：① 广告主端「提交企业认证」等弹窗按钮点击无反应，控制台 `ReferenceError: openForm is not defined`；② 四端右下角有「原型视图 / API 视图 / 退出登录」浮条；③ 媒体端「接入 SDK」直接显示「已接入」，而管理后台仍显示「未提交」且「核查并通过」禁用，收不到审核请求。
- 复现步骤：浏览器打开四端页面按上述按钮操作；`playwright-cli` 点击可稳定复现。
- 根因：
  1. 用户提供的四份「分割后」原型缺 `field` / `openForm` / `downloadHTML` 三个函数（原始 `adx-platform-prototype.html.bak` 含），导致所有弹窗类按钮报 ReferenceError。此前只验证页面能打开，未做点击验证。
  2. 页面被包在 iframe 外壳里，额外叠加登录框与视图切换浮条。
  3. 原型 `connectSDK()` 直接置 `ST.sdk=true`；`reviewMedia()` 的 SDK 列无条件读 `ST.sdk`，与 `mediaStatus` 无关，造成「未审核即已接入」的自相矛盾显示。
  4. `storage` 联动把其它端的 `ST.page` 也复制过来，导致一端操作后另一标签页面自动跳走。
- 解决：
  1. 从 `.bak` 精确补回三个缺失函数到四份原型（仓库 `docs/prototype/` 与用户目录同步），四份内联脚本均通过 `node --check`。
  2. 后端四端路由改为直接返回对应原型 HTML，彻底去掉 iframe 外壳、登录框与右下角浮条。
  3. 接入 SDK 改为提交「待审核」申请；平台 `approveMedia()` 通过后才置 `ST.sdk=true`；统一 `sdkLabel()` 按 `mediaStatus` 展示；未通过审核时质量分级显示「—」；兼容旧 localStorage 状态做归一化。
  4. `storage` 联动保留本地 `ST.page` / `ST.role`，只同步业务状态。
  5. 新增 `scripts/e2e_ui_test.js`（playwright-cli）：四端无浮条、媒体准入审核闭环、广告主认证审核请求、弹窗可用、控制台无报错，全部断言通过。
- 是否上升为约束：是 — 流程约束：任何 UI 交付必须用浏览器真实点击验证（含控制台无报错），只验证「页面能打开 / 返回 200」不算完成；引用外部原型前先校验其内联脚本完整性（与原始 `.bak` 对比函数集合）。
- 关联需求：FR-C01~C05 / FR-P02 / BR-08 / 四端页面验收

### [2026-12-04] F5.1 闸门回归：新增 cmd/bideval 无测试文件
- 分类标签：#闸门 #测试覆盖
- 现象：`go test -race ./...` 输出 `cmd/bideval [no test files]`，F5.1 S5 按「0 个测试被命中」判 FAIL。
- 复现步骤：新增 `cmd/bideval`（F5.3 评测器）后重跑 F5.1 闸门。
- 根因：F5.3 新建包时未同步补 `*_test.go`，违反 F5.1 已上升的流程约束「任何新增 Go 包必须至少携带一个测试文件」。
- 解决：为 `cmd/bideval` 补 `main_test.go`（LCG 固定种子可复现性），重跑 F5.1 恢复 PASS。
- 是否上升为约束：否（已有约束，属违反而非新增）
- 关联需求：F5.1 / F5.3

### [2026-12-04] C 端 Banner 计划「投放中」却只展示公益兜底
- 分类标签：#前端 #原型 #竞价 #可观测性
- 现象：广告主端「原神 / Banner」计划投放中、管理后台 Banner 广告位已通过，但 C 端顶部横幅位置显示「让绿色，成为生活的日常 · 公益广告」，看不到 Banner 广告。
- 复现步骤：用 playwright-cli 注入等价状态（3 计划/3 单元/3 已通过广告位，只给信息流单元「团子」上传创意「粉毛」），刷新 C 端读取 `ST.requests[].candidates[].reason`。
- 根因：并非页面未渲染，而是该触点竞价无赢家后退化为公益兜底。Banner 请求逐候选淘汰结果：`克鲁鲁=投放广告位不匹配`（开屏计划）、`团子=素材尺寸与广告位不符`（750×360 ≠ 640×100）、`美女=无已上线创意`（用户只给信息流单元上传了创意）。信息流请求「团子」胜出，所以只有信息流展示真实广告。业务判定本身正确，但页面把原因藏在管理后台的竞价明细里，C 端只显示「公益广告」，用户无法自查。
- 解决：
  1. 新增 `fallbackReason(r)`：把逐候选淘汰原因（创意类原因优先）回显到公益兜底卡片的副标题，如「公益兜底 · 无已上线创意、素材尺寸与广告位不符 等3项」。
  2. 新增 `consumerTools()`：C 端手机下方展示「触点素材自检」（缺哪些触点的可投放创意 + 本轮四触点结果 ✓/✗）与「补齐四触点素材」按钮。
  3. 新增 `fillDemoCreatives()`：复用 `seedCreatives()` 只补缺失创意、不覆盖用户已建计划/单元；清空旧请求后重发一轮四触点竞价，规避原型按历史请求数做伪随机流量分配时恰好漏掉某个触点。
  4. 四份原型（仓库 `docs/prototype/` 与用户目录）按两种 `consumerPage` 结构分别打补丁，内联脚本均通过 `node --check`。
  5. 新增 `scripts/e2e_banner_test.js`：复现兜底 → 校验原因可见 → 点击补齐 → 校验 Banner 展示真实广告（640×100 创意）与控制台零报错，全部断言通过；原有 `scripts/e2e_ui_test.js` 回归全绿。
- 是否上升为约束：是 — 流程约束：演示态「计划投放中 / 广告位已通过」与「实际展示」必须自洽；任何兜底展示必须同时回显淘汰原因，并提供可一键补齐的检查入口，禁止只显示「公益广告」让用户自行猜测。
- 关联需求：FR-C01~C05 / FR-P05 / FR-A05-04 / AC-11
