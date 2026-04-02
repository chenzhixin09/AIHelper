-- messages 表增加会话内单调序号，历史列表按 seq 排序（兼容旧数据 seq=0 时以 id 为次序）。
-- 引擎/字符集请与现有表保持一致；若库中已有 messages 表，执行前请备份。

ALTER TABLE `messages`
    ADD COLUMN `seq` BIGINT NOT NULL DEFAULT 0 COMMENT '会话内单调序号，由 Redis 分配，旧数据为 0' AFTER `is_user`;

-- 列表与最近消息查询：session_id + seq + id
CREATE INDEX `idx_messages_session_seq` ON `messages` (`session_id`, `seq`, `id`);
