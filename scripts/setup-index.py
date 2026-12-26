"""在本地开发库创建索引专用登录角色。凭据只保存在已忽略的 services/ai/.env。"""
import os
import secrets
from pathlib import Path
from urllib.parse import urlsplit, urlunsplit

import psycopg
from psycopg import sql

root = Path(__file__).resolve().parents[1]
config = root / "services/ai/.env"
if config.exists():
    raise SystemExit("已有 services/ai/.env，保留现有配置")
line = next(line for line in (root / "services/api/.env").read_text().splitlines()
            if line.startswith("DATABASE_URL="))
dsn = line.split("=", 1)[1]
url = urlsplit(dsn)
if url.hostname not in ("127.0.0.1", "localhost") or url.path != "/traceplan":
    raise SystemExit("仅用于本机 traceplan 开发库")
password = secrets.token_urlsafe(32)
user = "traceplan_index_local"
address = f"{user}:{password}@{url.hostname}:{url.port or 5432}"
index_dsn = urlunsplit((url.scheme, address, url.path, "", ""))
# 角色已存在时 CREATE 会直接失败，不重置既有密码或扩大已有账号权限。
# 普通应用角色通常无权建用户。允许仅本次初始化使用同一台本机数据库的管理员身份。
admin = os.getenv("TRACEPLAN_SETUP_USER")
credentials = {"user": admin, "password": os.environ["PGPASSWORD"]} if admin else {}
with psycopg.connect(dsn, **credentials) as db:
    db.execute(sql.SQL("CREATE ROLE {} LOGIN PASSWORD {}").format(sql.Identifier(user), sql.Literal(password)))
    db.execute("GRANT USAGE ON SCHEMA ai,app TO traceplan_index_local")
    db.execute("GRANT SELECT ON app.index_input TO traceplan_index_local")
    db.execute("GRANT SELECT,INSERT,UPDATE ON ai.index_heads TO traceplan_index_local")
    db.execute("GRANT SELECT,INSERT ON ai.processed_events TO traceplan_index_local")
    with config.open("x", encoding="utf-8") as output:
        output.write("TRACEPLAN_INDEX_DSN=" + index_dsn + "\n")
print("已创建本地索引账号和独立配置")
