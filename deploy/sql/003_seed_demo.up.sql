-- 003_seed_demo.up.sql
-- 演示态基础主体：登录返回的 subject_id = 1，计划/合约通过外键引用 advertiser(1)；
-- 广告位通过外键引用 media(1)。没有这两行，真实落库的第一次写入就会撞 FK。
-- 幂等：固定主键 + INSERT IGNORE。

INSERT IGNORE INTO advertiser (id, company, contact_phone, account_status, qual_status, credit_rating, balance, credit, frozen)
VALUES (1, '云合生品牌旗舰店', '13800000001', 'NORMAL', 'APPROVED', 'A', 0.0000, 0.0000, 0);

-- 演示环境只有一个媒体实体；media_demo 的 subject_id 也是 1，与广告位外键保持一致。
INSERT IGNORE INTO media (id, name, app_key, status, quality, blocked, share_ratio)
VALUES (1, '星耀传媒', 'demo-app-key-1', 'ACTIVE', 'A', 0, 0.7000);
