-- 记录只追加。标准的下标只在同一份不可变的需求快照中有意义。
CREATE TABLE app.acceptance_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_id uuid NOT NULL,
    version bigint NOT NULL,
    criterion integer NOT NULL CHECK (criterion >= 0),
    kind text NOT NULL CHECK (kind IN ('CODE','TEST','CI','MANUAL','PASS','RETURN')),
    note text NOT NULL CHECK (length(trim(note)) BETWEEN 1 AND 4000),
    author uuid NOT NULL REFERENCES app.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    task_id bigint,
    FOREIGN KEY (requirement_id,version) REFERENCES app.requirement_versions(requirement_id,version)
);
CREATE INDEX acceptance_history ON app.acceptance_events(requirement_id,version,criterion,id DESC);
