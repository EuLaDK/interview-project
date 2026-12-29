ALTER TABLE app.projects ADD COLUMN visibility_version bigint NOT NULL DEFAULT 1;
CREATE TABLE app.project_visibility_changes (
 project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
 version bigint NOT NULL,
 actor uuid NOT NULL REFERENCES app.users(id),
 internal_visible boolean NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(project_id,version)
);
