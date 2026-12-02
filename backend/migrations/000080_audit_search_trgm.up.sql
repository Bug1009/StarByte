-- ============================================================
-- 000080_audit_search_trgm.up.sql
-- L14：审计关键词查询对 path/request_params 做前后模糊匹配，
-- 普通 B-tree 无法命中，补 pg_trgm GIN 索引避免大表全表扫描。
-- ============================================================

CREATE INDEX IF NOT EXISTS idx_audit_logs_path_trgm
    ON audit_logs USING GIN (path gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_audit_logs_request_params_trgm
    ON audit_logs USING GIN (request_params gin_trgm_ops);
