-- 旧正文按需转换。快照保留原始文本，无法证明当时版本的旧引用不回填当前值。
ALTER TABLE app.documents ADD COLUMN content jsonb, ADD COLUMN format_version smallint NOT NULL DEFAULT 0,
    ADD CHECK ((format_version=0 AND content IS NULL) OR (format_version=1 AND content IS NOT NULL));
ALTER TABLE app.document_versions ADD COLUMN content jsonb, ADD COLUMN format_version smallint NOT NULL DEFAULT 0,
    ADD COLUMN reference_versions jsonb NOT NULL DEFAULT '{}';

-- 在保存文档时用同一条查询确定所有引用的版本，避免不同引用看到发布前后的混合状态。
CREATE OR REPLACE VIEW app.document_snapshot AS
 SELECT d.project_id,d.id AS document_id,d.version,d.title,d.body,d.visibility,d.author_id,
 ARRAY(SELECT r.user_id FROM app.document_readers r WHERE r.project_id=d.project_id AND r.document_id=d.id) AS readers,
 d.content,d.format_version,COALESCE((SELECT jsonb_object_agg(r.code,r.version) FROM app.requirements r
   WHERE r.project_id=d.project_id AND strpos(d.body,'['||r.code||']')>0),'{}'::jsonb) AS reference_versions
 FROM app.documents d;
