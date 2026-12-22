CREATE TABLE app.private_interviews (
    project_id uuid NOT NULL REFERENCES app.projects(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES app.users(id),
    version bigint NOT NULL DEFAULT 0,
    answers jsonb NOT NULL DEFAULT '{}',
    PRIMARY KEY (project_id, user_id)
);

CREATE TABLE app.interview_decisions (
    project_id uuid NOT NULL,
    code text NOT NULL,
    author_id uuid NOT NULL REFERENCES app.users(id),
    decision text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, code),
    FOREIGN KEY (project_id, code) REFERENCES app.requirements(project_id, code) ON DELETE CASCADE
);
