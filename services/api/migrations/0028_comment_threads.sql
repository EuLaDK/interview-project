-- 批注固定在原快照，回复和状态变更沿用父批注的可见范围。
ALTER TABLE app.document_comments
    ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    ADD COLUMN resolved boolean NOT NULL DEFAULT false;

CREATE TABLE app.comment_events (
    comment_id bigint NOT NULL REFERENCES app.document_comments(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 1),
    author_id uuid NOT NULL REFERENCES app.users(id),
    action text NOT NULL CHECK (action IN ('REPLY','RESOLVE','REOPEN')),
    message text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (comment_id,revision),
    CHECK ((action='REPLY' AND length(message) BETWEEN 1 AND 2000) OR
           (action<>'REPLY' AND message=''))
);
