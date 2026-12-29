CREATE TABLE app.workspace_members (
 workspace_id uuid NOT NULL REFERENCES app.workspaces(id) ON DELETE CASCADE,
 user_id uuid NOT NULL REFERENCES app.users(id),
 role text NOT NULL CHECK(role IN ('Owner','Admin','Member')),
 PRIMARY KEY(workspace_id,user_id)
);
CREATE UNIQUE INDEX workspace_owner ON app.workspace_members(workspace_id) WHERE role='Owner';
CREATE INDEX workspace_members_by_user ON app.workspace_members(user_id);
ALTER TABLE app.workspaces ADD COLUMN member_version bigint NOT NULL DEFAULT 1;
