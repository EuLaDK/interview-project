CREATE TABLE app.model_key_grants (
 workspace_id uuid NOT NULL,
 user_id uuid NOT NULL,
 provider text NOT NULL,
 key_version bigint NOT NULL,
 policy_version bigint NOT NULL,
 revision bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 active boolean NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(workspace_id,user_id,provider),
 FOREIGN KEY(workspace_id,user_id) REFERENCES app.workspace_members(workspace_id,user_id) ON DELETE CASCADE,
 FOREIGN KEY(user_id,provider) REFERENCES app.personal_model_keys(user_id,provider) ON DELETE CASCADE
);
