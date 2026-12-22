-- 旧记录没有机器可判定的测试结果，保留空值，不能把历史文本自动解释为通过。
ALTER TABLE app.acceptance_events
 ADD COLUMN pull_url text NOT NULL DEFAULT '',
 ADD COLUMN outcome text NOT NULL DEFAULT '' CHECK(outcome IN ('','SUCCESS','FAILURE','UNKNOWN'));
