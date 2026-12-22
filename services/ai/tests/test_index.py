"""用回滚事务验证 PostgreSQL 索引消费，不向开发项目提交测试资料。"""
import os
import unittest
from uuid import uuid4

import psycopg

from app.index import Event, consume


@unittest.skipUnless(os.getenv("TRACEPLAN_TEST_DATABASE_URL"), "需要已迁移的 PostgreSQL 测试库")
class IndexTests(unittest.TestCase):
    def test_replay_and_late_events(self):
        with psycopg.connect(os.environ["TRACEPLAN_TEST_DATABASE_URL"]) as db:
            with db.transaction(force_rollback=True):
                project = db.execute("SELECT id FROM app.projects LIMIT 1").fetchone()[0]
                code = "TEST-" + uuid4().hex

                def send(version):
                    event = Event(project=project, version=version, code=code, id=uuid4())
                    db.execute("INSERT INTO app.outbox(id,project_id,code,version) VALUES(%s,%s,%s,%s)",
                               (event.id, project, code, version))
                    consume(db, event)
                    consume(db, event)
                    count = db.execute("SELECT count(*) FROM ai.processed_events WHERE event_id=%s",
                                       (event.id,)).fetchone()[0]
                    self.assertEqual(count, 1)

                def head():
                    return db.execute("SELECT version,deleted FROM ai.index_heads WHERE project_id=%s AND code=%s",
                                      (project, code)).fetchone()

                db.execute("""INSERT INTO app.requirements(project_id,code,title,description,status,version)
                              VALUES(%s,%s,'测试','已确认','CONFIRMED',3)""", (project, code))
                send(3)
                send(1)
                self.assertEqual(head(), (3, False))
                # 只删除本事务创建的临时行，模拟来源已删除后又收到旧事件。
                db.execute("DELETE FROM app.requirements WHERE project_id=%s AND code=%s", (project, code))
                send(4)
                send(2)
                self.assertEqual(head(), (4, True))
