-- 保留原来的单份进行中访谈及版本号。仅用户主动保留为讨论时，才把内容移到此表。
CREATE TABLE app.interview_discussions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id uuid NOT NULL,
    user_id uuid NOT NULL,
    answers jsonb NOT NULL CHECK (jsonb_typeof(answers)='object' AND answers <> '{}'::jsonb),
    saved_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (project_id,user_id) REFERENCES app.private_interviews(project_id,user_id) ON DELETE CASCADE
);
CREATE INDEX interview_discussions_by_owner ON app.interview_discussions(project_id,user_id,id DESC);
