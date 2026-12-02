-- 000080_audit_search_trgm.down.sql
DROP INDEX IF EXISTS idx_audit_logs_request_params_trgm;
DROP INDEX IF EXISTS idx_audit_logs_path_trgm;
