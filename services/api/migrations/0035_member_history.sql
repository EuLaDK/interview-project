ALTER TABLE app.projects ADD COLUMN member_version bigint NOT NULL DEFAULT 1;
CREATE TABLE app.member_changes (
 project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
 version bigint NOT NULL,
 actor uuid NOT NULL REFERENCES app.users(id),
 subject uuid NOT NULL REFERENCES app.users(id),
 old_role text NOT NULL,
 new_role text NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(project_id,version),
 CHECK(old_role<>new_role)
);
