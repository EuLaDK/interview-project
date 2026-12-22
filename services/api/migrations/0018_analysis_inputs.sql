-- 只保存普通提案的规则输入版本及已核验原始结论，不保存用户答复或执行组。
ALTER TABLE app.analyses ADD COLUMN rule_inputs jsonb;
CREATE INDEX analysis_predecessor ON app.analyses(project_id,(report->>'previousReport'))
 WHERE report ? 'previousReport';
