ALTER TABLE app.projects ADD COLUMN internal_visible boolean NOT NULL DEFAULT false;

-- 仅用于读权限。显式成员保留项目角色，空间继承永远只读。
CREATE VIEW app.project_access AS
 SELECT project_id,user_id,role,false AS inherited FROM app.project_members
 UNION ALL
 SELECT p.id,w.user_id,'Viewer'::text,true FROM app.projects p
 JOIN app.workspace_members w ON w.workspace_id=p.workspace_id
 WHERE p.internal_visible AND NOT EXISTS(
  SELECT 1 FROM app.project_members m WHERE m.project_id=p.id AND m.user_id=w.user_id);
