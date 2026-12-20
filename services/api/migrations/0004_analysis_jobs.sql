-- 进程异常退出后，其他消费者可从领取时间判断该任务是否应重新执行。
ALTER TABLE app.analyses ADD COLUMN IF NOT EXISTS claimed_at timestamptz;
