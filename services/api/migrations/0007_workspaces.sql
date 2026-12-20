-- 保留演示项目原有的公开地址。旧账号也获得自己的个人空间。
CREATE TABLE app.workspaces (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    name text NOT NULL,
    personal_owner uuid UNIQUE REFERENCES app.users(id)
);
INSERT INTO app.workspaces(name) VALUES ('循迹工作室');
INSERT INTO app.workspaces(name,personal_owner) SELECT '个人空间',id FROM app.users;

ALTER TABLE app.projects ADD COLUMN number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    ADD COLUMN last_requirement bigint NOT NULL DEFAULT 0;
UPDATE app.projects SET workspace_id=(SELECT id FROM app.workspaces WHERE number=1),
    last_requirement=COALESCE((SELECT max(substring(code FROM 5)::bigint) FROM app.requirements
        WHERE project_id=app.projects.id AND code ~ '^REQ-[0-9]+$'),0);
ALTER TABLE app.projects ALTER COLUMN workspace_id SET NOT NULL,
    ADD FOREIGN KEY (workspace_id) REFERENCES app.workspaces(id);
CREATE INDEX project_members_by_user ON app.project_members(user_id);
