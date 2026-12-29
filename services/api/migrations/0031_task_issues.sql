ALTER TABLE app.tasks ADD COLUMN issue_url text,
 ADD COLUMN issue_state text CHECK(issue_state IN ('open','closed')),
 ADD COLUMN issue_updated_at timestamptz,
 ADD COLUMN issue_local_change boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX task_issue_link ON app.tasks(project_id,lower(issue_url)) WHERE issue_url IS NOT NULL;

CREATE TABLE app.github_issue_events (
 project_id uuid NOT NULL REFERENCES app.projects(id),
 delivery_id text NOT NULL,
 repository_id bigint NOT NULL,
 issue_number bigint NOT NULL,
 updated_at timestamptz NOT NULL,
 state text NOT NULL CHECK(state IN ('open','closed')),
 PRIMARY KEY(project_id,delivery_id),
 UNIQUE(project_id,repository_id,issue_number,updated_at,state)
);
