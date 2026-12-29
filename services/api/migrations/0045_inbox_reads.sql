CREATE TABLE app.inbox_reads (
 project_id uuid NOT NULL,
 user_id uuid NOT NULL,
 kind text NOT NULL,
 item_id text NOT NULL,
 revision text NOT NULL,
 read_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(project_id,user_id,kind,item_id),
 FOREIGN KEY(project_id,user_id) REFERENCES app.project_members(project_id,user_id) ON DELETE CASCADE
);
