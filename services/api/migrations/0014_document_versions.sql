-- 只回填当前确实存在的版本，不推测迁移前已覆盖的内容。
CREATE TABLE app.document_versions (
 project_id uuid NOT NULL,
 document_id bigint NOT NULL,
 version bigint NOT NULL,
 title text NOT NULL,
 body text NOT NULL,
 visibility text NOT NULL,
 author_id uuid,
 readers uuid[] NOT NULL DEFAULT '{}',
 PRIMARY KEY(project_id,document_id,version),
 FOREIGN KEY(project_id,document_id) REFERENCES app.documents(project_id,id) ON DELETE CASCADE
);
CREATE VIEW app.document_snapshot AS
 SELECT d.project_id,d.id AS document_id,d.version,d.title,d.body,d.visibility,d.author_id,
 ARRAY(SELECT r.user_id FROM app.document_readers r WHERE r.project_id=d.project_id AND r.document_id=d.id) AS readers
 FROM app.documents d;
INSERT INTO app.document_versions SELECT * FROM app.document_snapshot;
