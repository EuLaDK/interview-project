-- 本地投递仅传事件编号。索引进程只需读取这个投影，不需要读取用户、会话或未发布需求。
CREATE VIEW app.index_input AS
 SELECT o.id,o.project_id,o.code,o.version,r.version AS current_version,
 r.title,r.description,r.acceptance_criteria
 FROM app.outbox o LEFT JOIN app.requirements r
 ON r.project_id=o.project_id AND r.code=o.code AND r.status='CONFIRMED';
