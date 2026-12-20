from fastapi import APIRouter, HTTPException

from app.agents.impact.analyze import analyze
from app.schemas.impact import Proposal

router = APIRouter()


@router.post("/analyze")
def analyze_proposal(proposal: Proposal):
    # 只有这一层需要理解 HTTP，分析函数可以直接在测试中调用。
    try:
        return analyze(proposal)
    except ValueError as error:
        raise HTTPException(422, str(error)) from error
