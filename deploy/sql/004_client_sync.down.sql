-- 004_client_sync.down.sql
ALTER TABLE media_slot DROP KEY uk_slot_client, DROP COLUMN client_id;

ALTER TABLE creative
  DROP KEY uk_creative_client,
  DROP COLUMN material,
  DROP COLUMN client_id;

ALTER TABLE ad_unit DROP KEY uk_unit_client, DROP COLUMN client_id;

ALTER TABLE campaign
  DROP KEY uk_campaign_client,
  DROP COLUMN active,
  DROP COLUMN goal,
  DROP COLUMN end_hour,
  DROP COLUMN start_hour,
  DROP COLUMN touch,
  DROP COLUMN client_id;
