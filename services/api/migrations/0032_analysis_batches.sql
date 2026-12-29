-- 批次重试只存请求摘要和首份报告编号，报告正文仍由 analyses 管理。
CREATE TABLE app.analysis_batches (
    project_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES app.users(id),
    request_key text NOT NULL CHECK (char_length(request_key) BETWEEN 1 AND 128),
    request_digest bytea NOT NULL,
    first_id bigint NOT NULL,
    PRIMARY KEY (project_id,user_id,request_key),
    FOREIGN KEY (project_id,first_id) REFERENCES app.analyses(project_id,id) ON DELETE CASCADE
);
CREATE INDEX analyses_batch_lookup ON app.analyses(project_id,(report->>'batchId'),(report->>'groupId'));
