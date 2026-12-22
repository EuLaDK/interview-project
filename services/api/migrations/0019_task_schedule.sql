-- 迭代和目标发布版本独立于需求来源版本。已有任务默认未排期。
ALTER TABLE app.tasks
 ADD COLUMN iteration varchar(64) NOT NULL DEFAULT '',
 ADD COLUMN target_release varchar(64) NOT NULL DEFAULT '';
