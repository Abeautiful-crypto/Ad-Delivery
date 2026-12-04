-- 002_storage_align.down.sql
ALTER TABLE media_slot
  DROP COLUMN fallback_object_key,
  DROP COLUMN waterfall_json,
  DROP COLUMN height,
  DROP COLUMN width;

ALTER TABLE contract
  DROP KEY idx_contract_slot,
  DROP COLUMN exhausted,
  DROP COLUMN slot_id,
  DROP COLUMN advertiser_id;
