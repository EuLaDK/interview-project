CREATE TABLE app.personal_model_keys (
 user_id uuid NOT NULL REFERENCES app.users(id) ON DELETE CASCADE,
 provider text NOT NULL CHECK(provider IN ('openai','deepseek','anthropic')),
 version bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 sealed bytea NOT NULL,
 suffix text NOT NULL CHECK(char_length(suffix)=4),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(user_id,provider)
);
