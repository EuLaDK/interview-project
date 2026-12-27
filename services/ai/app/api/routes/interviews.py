from fastapi import APIRouter
from pydantic import BaseModel, ConfigDict, Field

from app.agents.interview.interview import guide

router = APIRouter()


class InterviewInput(BaseModel):
    # 禁止附带私人备注、账户和历史会话，即使调用方误发也不会送入生成逻辑。
    model_config = ConfigDict(extra="forbid", str_strip_whitespace=True)
    goal: str = Field(max_length=160)
    rule: str = Field(max_length=12000)
    test: str = Field(max_length=12000)


@router.post("/interview/guide")
def next_question(data: InterviewInput):
    return guide(data.goal, data.rule, data.test)
