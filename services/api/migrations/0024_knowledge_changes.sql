-- 迁移前的项目修订号没有逐次来源，不倒推当时的操作。
CREATE TABLE app.knowledge_changes (
    project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 0),
    action text NOT NULL CHECK (action IN ('PUBLISH','CONFIRM','RETIRE')),
    analysis_id bigint,
    relation_id bigint REFERENCES app.relations(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id,revision),
    FOREIGN KEY (project_id,analysis_id) REFERENCES app.approvals(project_id,analysis_id),
    CHECK ((action='PUBLISH' AND analysis_id IS NOT NULL AND relation_id IS NULL)
        OR (action<>'PUBLISH' AND analysis_id IS NULL AND relation_id IS NOT NULL))
);
