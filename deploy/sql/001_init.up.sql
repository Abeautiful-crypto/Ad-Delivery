-- =============================================================================
-- 广告投放与程序化变现系统 · 初始化 DDL（P0 · F0.2 / WBS T02）
-- =============================================================================
-- 设计基线：
--   金额统一 DECIMAL(18,4)，禁止浮点列（铁律 1）
--   时间 DATETIME(3)，UTC 存储（事件去重依赖毫秒精度）
--   业务表 soft delete；流水类表只增不改（铁律 12）
--   合约唯一：UNIQUE(campaign_id, media_id)
--   幂等：consumption UNIQUE(request_id, event_type)（铁律 2）
--   结算幂等：settlement UNIQUE(media_id, period)（铁律 11）
--   余额非负：advertiser CHECK(balance >= 0)
-- 核心 11 表：advertiser / campaign / ad_unit / creative / audit_timeline /
--             media_slot / contract / bid_request / bid_candidate /
--             consumption / settlement
-- 支撑表：media（广告位归属主体）/ recharge_record（充值流水）/ operation_log（审计）
-- =============================================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- -----------------------------------------------------------------------------
-- 1. advertiser 广告主账户（账户状态与资质状态分离）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS advertiser (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  company         VARCHAR(128)    NOT NULL COMMENT '企业主体名称',
  contact_phone   VARCHAR(32)     NULL     COMMENT '联系电话（展示脱敏）',
  account_status  VARCHAR(20)     NOT NULL DEFAULT 'PENDING_SUBMIT'
                  COMMENT '待提交/待审核/正常/冻结/拒绝',
  qual_status     VARCHAR(20)     NOT NULL DEFAULT 'PENDING' COMMENT '资质状态',
  credit_rating   VARCHAR(8)      NOT NULL DEFAULT 'A'       COMMENT '信用评级',
  balance         DECIMAL(18,4)   NOT NULL DEFAULT 0.0000    COMMENT '可用余额（元）',
  credit          DECIMAL(18,4)   NOT NULL DEFAULT 0.0000    COMMENT '信用额度（元）',
  frozen          TINYINT(1)      NOT NULL DEFAULT 0         COMMENT '是否冻结',
  created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at      DATETIME(3)     NULL,
  PRIMARY KEY (id),
  KEY idx_advertiser_status (account_status),
  CONSTRAINT chk_advertiser_balance CHECK (balance >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='广告主账户';

-- -----------------------------------------------------------------------------
-- 2. campaign 广告计划（预算 / 投放时段 / 投放目标）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS campaign (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  advertiser_id BIGINT UNSIGNED NOT NULL,
  name          VARCHAR(128)    NOT NULL,
  budget        DECIMAL(18,4)   NOT NULL COMMENT '计划预算（元）',
  period_start  DATETIME(3)     NULL     COMMENT '投放开始',
  period_end    DATETIME(3)     NULL     COMMENT '投放结束',
  target        VARCHAR(64)     NULL     COMMENT '投放目标',
  status        VARCHAR(20)     NOT NULL DEFAULT 'DRAFT' COMMENT '草稿/投放中/暂停/已删除',
  created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at    DATETIME(3)     NULL,
  PRIMARY KEY (id),
  KEY idx_campaign_advertiser (advertiser_id),
  CONSTRAINT fk_campaign_advertiser FOREIGN KEY (advertiser_id) REFERENCES advertiser (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='广告计划';

-- -----------------------------------------------------------------------------
-- 3. ad_unit 广告单元（定向 + 出价，竞价最小单位）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS ad_unit (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  campaign_id   BIGINT UNSIGNED NOT NULL,
  name          VARCHAR(128)    NOT NULL,
  targeting_json JSON           NULL     COMMENT '六维定向：地域/时段/人群/兴趣/设备/网络',
  bid_type      VARCHAR(10)     NOT NULL DEFAULT 'CPM' COMMENT 'CPM/CPC/oCPX',
  bid           DECIMAL(18,4)   NOT NULL DEFAULT 0.0000 COMMENT '出价（元）',
  daily_cap     DECIMAL(18,4)   NOT NULL DEFAULT 0.0000 COMMENT '日限额（元）',
  status        VARCHAR(20)     NOT NULL DEFAULT 'DRAFT',
  created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at    DATETIME(3)     NULL,
  PRIMARY KEY (id),
  KEY idx_unit_campaign (campaign_id),
  CONSTRAINT fk_unit_campaign FOREIGN KEY (campaign_id) REFERENCES campaign (id),
  CONSTRAINT chk_unit_bid_type CHECK (bid_type IN ('CPM','CPC','oCPX')),
  CONSTRAINT chk_unit_daily_cap CHECK (daily_cap > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='广告单元';

-- -----------------------------------------------------------------------------
-- 4. creative 广告创意（素材 / 落地页 / 审核状态）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS creative (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  unit_id       BIGINT UNSIGNED NOT NULL,
  name          VARCHAR(128)    NOT NULL,
  object_key    VARCHAR(255)    NULL     COMMENT 'MinIO object key，不存二进制',
  sha256        CHAR(64)        NULL     COMMENT '素材哈希',
  image_url     VARCHAR(512)    NULL     COMMENT '回显/预签名地址（短时）',
  landing_url   VARCHAR(512)    NULL     COMMENT '落地页',
  audit_status  VARCHAR(20)     NOT NULL DEFAULT 'PENDING_MACHINE'
                COMMENT '待机审/待人工复核/已上线/已拒绝',
  size          VARCHAR(32)     NULL     COMMENT '素材尺寸，如 1080x1920',
  created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at    DATETIME(3)     NULL,
  PRIMARY KEY (id),
  KEY idx_creative_unit (unit_id),
  KEY idx_creative_audit (audit_status),
  CONSTRAINT fk_creative_unit FOREIGN KEY (unit_id) REFERENCES ad_unit (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='广告创意';

-- -----------------------------------------------------------------------------
-- 5. audit_timeline 审核时间线（只增，不留痕即失败）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS audit_timeline (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  creative_id BIGINT UNSIGNED NOT NULL,
  from_status VARCHAR(20)     NULL,
  to_status   VARCHAR(20)     NOT NULL,
  reason      VARCHAR(512)    NULL,
  operator    VARCHAR(64)     NOT NULL,
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_timeline_creative (creative_id, created_at),
  CONSTRAINT fk_timeline_creative FOREIGN KEY (creative_id) REFERENCES creative (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='创意审核时间线';

-- -----------------------------------------------------------------------------
-- 6. media 媒体（流量方主体，支撑 media_slot / contract）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS media (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name        VARCHAR(128)    NOT NULL,
  app_key     VARCHAR(64)     NOT NULL COMMENT 'SDK App Key',
  status      VARCHAR(20)     NOT NULL DEFAULT 'PENDING' COMMENT '待审核/正常/冻结/拒绝',
  quality     VARCHAR(16)     NOT NULL DEFAULT 'B'       COMMENT '流量质量分级',
  blocked     TINYINT(1)      NOT NULL DEFAULT 0         COMMENT '是否黑名单',
  share_ratio DECIMAL(5,4)    NOT NULL DEFAULT 0.7000    COMMENT '媒体分成比例（0-1）',
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)     NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_media_app_key (app_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='媒体主体';

-- -----------------------------------------------------------------------------
-- 7. media_slot 广告位（尺寸 / 底价 / 竞价或瀑布流）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS media_slot (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  media_id    BIGINT UNSIGNED NOT NULL,
  name        VARCHAR(128)    NOT NULL,
  size        VARCHAR(32)     NOT NULL COMMENT '尺寸规格',
  floor_price DECIMAL(18,4)   NOT NULL DEFAULT 0.0000 COMMENT '广告位底价 eCPM',
  mode        VARCHAR(16)     NOT NULL DEFAULT 'AUCTION' COMMENT 'AUCTION 竞价 / WATERFALL 瀑布流',
  status      VARCHAR(20)     NOT NULL DEFAULT 'PENDING' COMMENT '待审核/正常/拒绝',
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)     NULL,
  PRIMARY KEY (id),
  KEY idx_slot_media (media_id),
  CONSTRAINT fk_slot_media FOREIGN KEY (media_id) REFERENCES media (id),
  CONSTRAINT chk_slot_mode CHECK (mode IN ('AUCTION','WATERFALL'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='广告位';

-- -----------------------------------------------------------------------------
-- 8. contract 保量合约（待媒体确认不占流量；执行中才进优先池）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS contract (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  campaign_id BIGINT UNSIGNED NOT NULL,
  media_id    BIGINT UNSIGNED NOT NULL,
  lock_count  BIGINT          NOT NULL DEFAULT 0 COMMENT '锁定请求数',
  delivered   BIGINT          NOT NULL DEFAULT 0 COMMENT '已交付数',
  status      VARCHAR(20)     NOT NULL DEFAULT 'PENDING_MEDIA'
              COMMENT '待媒体确认/执行中/已暂停/已完成/已撤回',
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at  DATETIME(3)     NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_contract_campaign_media (campaign_id, media_id),
  KEY idx_contract_status (status),
  CONSTRAINT fk_contract_campaign FOREIGN KEY (campaign_id) REFERENCES campaign (id),
  CONSTRAINT fk_contract_media FOREIGN KEY (media_id) REFERENCES media (id),
  CONSTRAINT chk_contract_delivered CHECK (delivered >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='保量合约';

-- -----------------------------------------------------------------------------
-- 9. bid_request 竞价请求快照（投放诊断数据源，只增）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS bid_request (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  request_id CHAR(36)        NOT NULL COMMENT '请求唯一标识，Kafka 分区键',
  slot_id    BIGINT UNSIGNED NOT NULL,
  ts         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  winner_id  BIGINT UNSIGNED NULL COMMENT '赢家单元 ID，无赢家为空',
  fallback   TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '是否公益兜底',
  PRIMARY KEY (id),
  UNIQUE KEY uk_bid_request_id (request_id),
  KEY idx_bid_request_slot_ts (slot_id, ts),
  CONSTRAINT fk_bid_request_slot FOREIGN KEY (slot_id) REFERENCES media_slot (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='竞价请求快照';

-- -----------------------------------------------------------------------------
-- 10. bid_candidate 竞价候选与淘汰原因（每个落选都必须有原因）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS bid_candidate (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  request_id      CHAR(36)        NOT NULL,
  unit_id         BIGINT UNSIGNED NOT NULL,
  creative_id     BIGINT UNSIGNED NULL,
  ecpm            DECIMAL(18,4)   NOT NULL DEFAULT 0.0000,
  eliminate_reason VARCHAR(64)    NULL COMMENT '赢家为空；落选填枚举原因',
  PRIMARY KEY (id),
  KEY idx_candidate_request (request_id),
  KEY idx_candidate_unit (unit_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='竞价候选';

-- -----------------------------------------------------------------------------
-- 11. consumption 消费流水（幂等 + 分账快照，只增不改）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS consumption (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  request_id    CHAR(36)        NOT NULL,
  event_type    VARCHAR(16)     NOT NULL COMMENT 'impression/click/conversion',
  advertiser_id BIGINT UNSIGNED NOT NULL,
  media_id      BIGINT UNSIGNED NOT NULL,
  amount        DECIMAL(18,4)   NOT NULL DEFAULT 0.0000 COMMENT '扣费金额（元）',
  share_ratio   DECIMAL(5,4)    NOT NULL DEFAULT 0.0000 COMMENT '扣费瞬间分账比例快照',
  created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_consumption_request_event (request_id, event_type),
  KEY idx_consumption_adv (advertiser_id, created_at),
  KEY idx_consumption_media (media_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='消费流水';

-- -----------------------------------------------------------------------------
-- 12. settlement 结算单（同媒体同周期只产出 1 张）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS settlement (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  media_id   BIGINT UNSIGNED NOT NULL,
  period     VARCHAR(10)     NOT NULL COMMENT '结算周期，如 2026-12',
  amount     DECIMAL(18,4)   NOT NULL DEFAULT 0.0000 COMMENT '结算金额 = Σ(消费 × 快照比例)',
  status     VARCHAR(20)     NOT NULL DEFAULT 'PENDING' COMMENT '待对账/已结算',
  created_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_settlement_media_period (media_id, period),
  CONSTRAINT fk_settlement_media FOREIGN KEY (media_id) REFERENCES media (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='结算单';

-- -----------------------------------------------------------------------------
-- 13. recharge_record 充值流水（只增不改，支撑 F2.1）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS recharge_record (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  advertiser_id BIGINT UNSIGNED NOT NULL,
  amount        DECIMAL(18,4)   NOT NULL COMMENT '充值金额（元）',
  balance_after DECIMAL(18,4)   NOT NULL COMMENT '充值后余额快照',
  channel       VARCHAR(32)     NOT NULL DEFAULT 'MANUAL',
  created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_recharge_adv (advertiser_id, created_at),
  CONSTRAINT fk_recharge_advertiser FOREIGN KEY (advertiser_id) REFERENCES advertiser (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='充值流水';

-- -----------------------------------------------------------------------------
-- 14. operation_log 操作日志（审计，支撑 F4.5）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS operation_log (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  operator   VARCHAR(64)     NOT NULL,
  role       VARCHAR(20)     NOT NULL,
  ip         VARCHAR(45)     NULL,
  action     VARCHAR(64)     NOT NULL,
  target     VARCHAR(128)    NULL,
  detail     TEXT            NULL,
  request_id CHAR(36)        NULL,
  created_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_oplog_operator (operator, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='操作日志';

SET FOREIGN_KEY_CHECKS = 1;
