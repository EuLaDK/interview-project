"""本地索引消费。事件只有编号和版本，正式原文来自只读视图。"""
import hashlib
import os
from pathlib import Path
from uuid import UUID

import psycopg
from psycopg.types.json import Jsonb
from pydantic import BaseModel

from app.retrieval import Search, features


def configured_dsn():
    # 只读取 AI 服务自己的配置，绝不回退到 Go 的业务库管理员凭据。
    if dsn := os.getenv("TRACEPLAN_INDEX_DSN"):
        return dsn
    config = Path(__file__).resolve().parents[1] / ".env"
    if config.is_file():
        for line in config.read_text(encoding="utf-8").splitlines():
            if line.startswith("TRACEPLAN_INDEX_DSN="):
                return line.split("=", 1)[1].strip()
    return ""


class Event(BaseModel):
    id: UUID
    project: UUID
    code: str
    version: int


def fingerprint(text: str):
    return hashlib.sha256(text.encode()).hexdigest()


def connect():
    return psycopg.connect(configured_dsn(), connect_timeout=2,
                           options="-c statement_timeout=2400")


def consume(db, event: Event):
    row = db.execute("""SELECT current_version,title,description,acceptance_criteria
        FROM app.index_input WHERE id=%s AND project_id=%s AND code=%s AND version=%s""",
        (event.id, event.project, event.code, event.version)).fetchone()
    if row is None:
        raise ValueError("事件不匹配")
    # 去重记录与索引处在同一事务中，写入失败时不能把事件永久标成已处理。
    if not db.execute("""INSERT INTO ai.processed_events(consumer,event_id)
            VALUES('terms-v1',%s) ON CONFLICT DO NOTHING RETURNING event_id""", (event.id,)).fetchone():
        return
    version, title, description, criteria = row
    deleted = version is None
    if version is not None and version < event.version:
        raise ValueError("来源版本落后")
    text = "" if deleted else "\n".join([title, description, *(criteria or [])])
    # 乱序时直接索引当前正式内容。墓碑优先于同版本的迟到更新。
    db.execute("""INSERT INTO ai.index_heads(project_id,code,version,fingerprint,terms,deleted)
        VALUES(%s,%s,%s,%s,%s,%s)
        ON CONFLICT(project_id,code) DO UPDATE SET version=excluded.version,
        fingerprint=excluded.fingerprint,terms=excluded.terms,deleted=excluded.deleted
        WHERE excluded.version>ai.index_heads.version OR
        (excluded.version=ai.index_heads.version AND excluded.deleted)""",
        (event.project, event.code, version or event.version, fingerprint(text), Jsonb(features(text)), deleted))


def cached(search: Search) -> dict:
    if not search.project or not search.sources or not configured_dsn():
        return {}
    try:
        with connect() as db:
            rows = db.execute("""SELECT code,version,fingerprint,terms FROM ai.index_heads
                WHERE project_id=%s AND code=ANY(%s) AND NOT deleted""",
                (UUID(search.project), list(search.sources))).fetchall()
    except (psycopg.Error, ValueError):
        # 索引暂时不可用时按本次授权的原文计算，不能回退到旧版本。
        return {}
    return {code: terms for code, version, digest, terms in rows
            if search.versions.get(code) == version and fingerprint(search.sources[code]) == digest}
