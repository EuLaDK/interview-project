from fastapi import FastAPI

from app.api.routes.analyses import router

app = FastAPI(title="循迹 · 本地规则模拟")
app.include_router(router)


@app.get("/health")
def health():
    return {"ok": True, "mode": "mock"}
