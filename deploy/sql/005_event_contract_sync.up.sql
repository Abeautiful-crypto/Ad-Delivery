-- 005_event_contract_sync.up.sql
-- 1) consumption 增加归因列：事件上报带 unit_id/creative_id 时可直接回溯投放对象。
--    幂等去重键 uk_consumption_request_event (request_id, event_type) 已在 001 建好。
-- 2) contract 增加 client_id/plan_client_id，让原型的合约也能按业务键同步。

ALTER TABLE consumption
  ADD COLUMN unit_id     BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER event_type,
  ADD COLUMN creative_id BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER unit_id;

ALTER TABLE contract
  ADD COLUMN client_id      VARCHAR(64) NULL COMMENT '原型侧业务键' AFTER id,
  ADD COLUMN plan_client_id VARCHAR(64) NOT NULL DEFAULT '' COMMENT '原型侧计划业务键' AFTER client_id,
  ADD UNIQUE KEY uk_contract_client (client_id);
