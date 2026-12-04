-- 002_storage_align.up.sql
-- 让 001 的表结构容纳领域对象里已有、但建表时漏掉的字段：
--   contract.advertiser_id / slot_id / exhausted（合约必须能按广告位查询，且记录达量释放）
--   media_slot.width / height / waterfall_json / fallback_object_key（尺寸、瀑布流顺序、公益兜底）
-- 均为可重复执行的幂等 DDL 之外的普通 ALTER，仅执行一次；重复执行会报 duplicate column。

ALTER TABLE contract
  ADD COLUMN advertiser_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER id,
  ADD COLUMN slot_id       BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER media_id,
  ADD COLUMN exhausted     TINYINT(1)      NOT NULL DEFAULT 0 COMMENT '当日达量后置位，流量释放回 ADX' AFTER status,
  ADD KEY idx_contract_slot (slot_id);

-- 当前领域对象 Contract 只建模「账户 + 媒体 + 广告位 + 锁量」，没有计划维度，
-- 无法在不伪造关联的前提下写入 campaign_id；因此放开为可空（外键仍生效，NULL 不触发）。
ALTER TABLE contract
  MODIFY COLUMN campaign_id BIGINT UNSIGNED NULL COMMENT '关联计划（领域对象未建模，可空）';

ALTER TABLE media_slot
  ADD COLUMN width               INT          NOT NULL DEFAULT 0 AFTER name,
  ADD COLUMN height              INT          NOT NULL DEFAULT 0 AFTER width,
  ADD COLUMN waterfall_json      TEXT         NULL     COMMENT '瀑布流询问顺序（单元 ID 数组）' AFTER mode,
  ADD COLUMN fallback_object_key VARCHAR(255) NOT NULL DEFAULT '' COMMENT '公益兜底素材 key' AFTER waterfall_json;
