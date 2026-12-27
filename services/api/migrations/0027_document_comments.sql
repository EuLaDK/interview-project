-- 批注始终属于提交时的快照。正文改版后不会尝试将相同文字自动匹配到另一个位置。
CREATE TABLE app.document_comments (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id uuid NOT NULL,
    document_id bigint NOT NULL,
    version bigint NOT NULL,
    author_id uuid NOT NULL REFERENCES app.users(id),
    start_offset integer NOT NULL CHECK (start_offset >= 0),
    quote text NOT NULL CHECK (length(quote) BETWEEN 1 AND 1000),
    message text NOT NULL CHECK (length(message) BETWEEN 1 AND 2000),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(project_id,document_id,version) REFERENCES app.document_versions(project_id,document_id,version) ON DELETE CASCADE
);
CREATE INDEX comments_by_version ON app.document_comments(project_id,document_id,version,id);
