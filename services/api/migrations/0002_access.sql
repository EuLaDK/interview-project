CREATE TABLE IF NOT EXISTS app.users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL UNIQUE,
    password_hash text NOT NULL
);

-- 浏览器持有随机令牌，数据库只存摘要，退出时删除对应行。
CREATE TABLE IF NOT EXISTS app.sessions (
    token_hash text PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES app.users(id),
    expires_at timestamptz NOT NULL
);

CREATE TABLE IF NOT EXISTS app.project_members (
    project_id uuid NOT NULL REFERENCES app.projects(id),
    user_id uuid NOT NULL REFERENCES app.users(id),
    role text NOT NULL CHECK (role IN ('Owner','Admin','Member','Viewer')),
    PRIMARY KEY (project_id,user_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS one_project_owner ON app.project_members(project_id) WHERE role='Owner';
