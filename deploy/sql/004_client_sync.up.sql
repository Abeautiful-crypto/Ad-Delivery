-- 004_client_sync.up.sql
-- 原型页面用字符串 client_id（如 CP-MX8J...）标识实体，数据库用自增主键。
-- 增加 client_id 作为幂等 upsert 的业务键，并补齐原型有、表里没有的投放字段。

ALTER TABLE campaign
  ADD COLUMN client_id  VARCHAR(64) NULL COMMENT '原型侧业务键，用于同步幂等' AFTER id,
  ADD COLUMN touch      VARCHAR(16) NOT NULL DEFAULT '' COMMENT '投放广告位：开屏/信息流/Banner/激励视频' AFTER name,
  ADD COLUMN start_hour TINYINT     NOT NULL DEFAULT 0  COMMENT '投放开始小时' AFTER budget,
  ADD COLUMN end_hour   TINYINT     NOT NULL DEFAULT 24 COMMENT '投放结束小时' AFTER start_hour,
  ADD COLUMN goal       VARCHAR(32) NOT NULL DEFAULT '' COMMENT '投放目标' AFTER target,
  ADD COLUMN active     TINYINT(1)  NOT NULL DEFAULT 1  COMMENT '是否投放中' AFTER status,
  ADD UNIQUE KEY uk_campaign_client (client_id);

ALTER TABLE ad_unit
  ADD COLUMN client_id VARCHAR(64) NULL COMMENT '原型侧业务键' AFTER id,
  ADD UNIQUE KEY uk_unit_client (client_id);

ALTER TABLE creative
  ADD COLUMN client_id VARCHAR(64) NULL COMMENT '原型侧业务键' AFTER id,
  ADD COLUMN material  VARCHAR(32) NOT NULL DEFAULT '' COMMENT '素材类型',
  ADD UNIQUE KEY uk_creative_client (client_id);

ALTER TABLE media_slot
  ADD COLUMN client_id VARCHAR(64) NULL COMMENT '原型侧业务键' AFTER id,
  ADD UNIQUE KEY uk_slot_client (client_id);
