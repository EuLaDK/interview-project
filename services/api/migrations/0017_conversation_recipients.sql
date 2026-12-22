ALTER TABLE app.conversations DROP CONSTRAINT conversations_audience_check,
 ADD CONSTRAINT conversations_audience_check CHECK (audience IN ('personal','project','supplement','selected')),
 ADD UNIQUE(project_id,id);

CREATE TABLE app.conversation_recipients (
 project_id uuid NOT NULL,
 conversation_id bigint NOT NULL,
 user_id uuid NOT NULL,
 PRIMARY KEY(project_id,conversation_id,user_id),
 FOREIGN KEY(project_id,conversation_id) REFERENCES app.conversations(project_id,id) ON DELETE CASCADE,
 FOREIGN KEY(project_id,user_id) REFERENCES app.project_members(project_id,user_id) ON DELETE CASCADE
);
