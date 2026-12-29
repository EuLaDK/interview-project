-- 同一 PR 的不同提交、检查名称与 GitHub App 分开记录。重跑按检查编号和完成时间排序。
CREATE TABLE app.github_checks (
    project_id uuid NOT NULL REFERENCES app.projects(id),
    repository_id bigint NOT NULL,
    pull_url text NOT NULL,
    delivery_id text NOT NULL,
    run_id bigint NOT NULL,
    check_key text NOT NULL,
    name text NOT NULL,
    head_sha text NOT NULL,
    outcome text NOT NULL CHECK(outcome IN ('SUCCESS','FAILURE','UNKNOWN')),
    completed_at timestamptz NOT NULL,
    PRIMARY KEY (project_id,repository_id,pull_url,check_key)
);
ALTER TABLE app.acceptance_events
    ADD COLUMN check_key text NOT NULL DEFAULT '',
    ADD COLUMN check_run bigint,
    DROP CONSTRAINT acceptance_events_check,
    ADD CHECK ((author IS NULL) = (kind='MERGE' OR check_key<>'')),
    ADD CHECK ((check_key='' AND check_run IS NULL) OR (check_key<>'' AND kind='CI' AND check_run IS NOT NULL));
CREATE INDEX checks_by_pr ON app.github_checks(project_id,lower(pull_url));
