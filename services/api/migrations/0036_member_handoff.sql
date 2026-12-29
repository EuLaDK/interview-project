ALTER TABLE app.member_changes
 ADD COLUMN successor uuid REFERENCES app.users(id),
 ADD COLUMN handed_off bigint NOT NULL DEFAULT 0 CHECK (handed_off>=0);
