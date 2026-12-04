-- 006_slot_touch.up.sql
-- 广告位需要记录所属触点（开屏/信息流/Banner/激励视频），否则 C 端无法按触点取广告位。
ALTER TABLE media_slot
  ADD COLUMN touch VARCHAR(16) NOT NULL DEFAULT '' COMMENT '触点：开屏/信息流/Banner/激励视频' AFTER size;
