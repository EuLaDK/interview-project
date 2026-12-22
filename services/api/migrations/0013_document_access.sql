-- 旧文档保留项目可见范围，不猜测历史作者。无作者文档的范围由项目负责人管理。
ALTER TABLE app.documents ADD COLUMN author_id uuid REFERENCES app.users(id),
 ADD COLUMN visibility text NOT NULL DEFAULT 'PROJECT'
 CHECK (visibility IN ('PROJECT','MANAGERS','SELECTED','PRIVATE'));

CREATE TABLE app.document_readers (
 project_id uuid NOT NULL,
 document_id bigint NOT NULL,
 user_id uuid NOT NULL,
 PRIMARY KEY(project_id,document_id,user_id),
 FOREIGN KEY(project_id,document_id) REFERENCES app.documents(project_id,id) ON DELETE CASCADE,
 -- 移除成员时同步撤销邀请，重新加入项目也不会自动恢复指定授权。
 FOREIGN KEY(project_id,user_id) REFERENCES app.project_members(project_id,user_id) ON DELETE CASCADE
);
