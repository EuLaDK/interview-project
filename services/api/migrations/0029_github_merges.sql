-- 只保存关联验收所需的 PR 元数据。不保存密钥、原始载荷或个人资料。
CREATE TABLE app.github_merges (
    project_id uuid NOT NULL REFERENCES app.projects(id),
    delivery_id text NOT NULL,
    repository_id bigint NOT NULL CHECK (repository_id > 0),
    pull_number bigint NOT NULL CHECK (pull_number > 0),
    pull_url text NOT NULL,
    merged_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id,delivery_id),
    UNIQUE (project_id,repository_id,pull_number)
);
CREATE INDEX github_merges_by_url ON app.github_merges(project_id,lower(pull_url));

ALTER TABLE app.acceptance_events
    DROP CONSTRAINT acceptance_events_kind_check,
    ADD CHECK (kind IN ('CODE','TEST','CI','MANUAL','PASS','RETURN','MERGE')),
    ALTER COLUMN author DROP NOT NULL,
    ADD CHECK ((kind='MERGE') = (author IS NULL));
CREATE UNIQUE INDEX merged_once_per_criterion ON app.acceptance_events
    (requirement_id,version,criterion,lower(pull_url)) WHERE kind='MERGE';
