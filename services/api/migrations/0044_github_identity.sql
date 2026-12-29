CREATE TABLE app.github_identities (
 github_id bigint PRIMARY KEY CHECK(github_id>0),
 user_id uuid NOT NULL UNIQUE REFERENCES app.users(id) ON DELETE CASCADE,
 needs_email boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE app.login_challenges (
 token_hash text PRIMARY KEY,
 state_hash text UNIQUE,
 github_id bigint,
 email text,
 expires_at timestamptz NOT NULL DEFAULT clock_timestamp()+interval '10 minutes',
 CHECK ((state_hash IS NOT NULL AND github_id IS NULL AND email IS NULL)
   OR (state_hash IS NULL AND github_id IS NOT NULL AND email IS NOT NULL))
);
CREATE INDEX login_expiry ON app.login_challenges(expires_at);
