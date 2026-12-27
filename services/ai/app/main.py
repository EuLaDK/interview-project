from fastapi import FastAPI, HTTPException
import psycopg
from app.index import Event, cached, configured_dsn, connect, consume

from app.api.routes.acceptance import router as acceptance_router
from app.api.routes.analyses import router
from app.api.routes.documents import router as document_router
from app.api.routes.interviews import router as interview_router
from app.api.routes.planning import router as planning_router
from app.retrieval import Search, rank

app = FastAPI(title="循迹 · 本地规则模拟")
app.include_router(router)
app.include_router(acceptance_router)
app.include_router(document_router)
app.include_router(interview_router)
app.include_router(planning_router)


@app.post("/search")
def search(data: Search):
    return rank(data, cached(data))


@app.post("/index")
def index(event: Event):
    if not configured_dsn():
        raise HTTPException(503, "索引数据库未配置")
    try:
        with connect() as db:
            consume(db, event)
    except ValueError as error:
        raise HTTPException(409, str(error)) from error
    except psycopg.Error as error:
        raise HTTPException(503, "索引写入失败") from error
    return event


@app.get("/health")
def health():
    return {"ok": True, "mode": "mock", "indexConfigured": bool(configured_dsn())}
