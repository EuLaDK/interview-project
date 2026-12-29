ALTER TABLE app.workspaces
 ADD COLUMN model_providers jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(model_providers)='array'),
 ADD COLUMN personal_keys_allowed boolean NOT NULL DEFAULT false,
 ADD COLUMN policy_version bigint NOT NULL DEFAULT 1;

CREATE TABLE app.model_policy_changes (
 workspace_id uuid NOT NULL REFERENCES app.workspaces(id) ON DELETE CASCADE,
 version bigint NOT NULL,
 actor uuid NOT NULL REFERENCES app.users(id),
 providers jsonb NOT NULL,
 personal_keys_allowed boolean NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(workspace_id,version)
);

ALTER TABLE app.model_reservations
 ADD COLUMN provider text NOT NULL DEFAULT '',
 ADD COLUMN policy_version bigint;
