from typing import Literal

from fastapi import APIRouter
from pydantic import BaseModel, ConfigDict, Field

from app.agents.document.selection import suggest

router = APIRouter()


class Selection(BaseModel):
    # 不接收文档、账号或项目上下文，模拟服务只处理用户明确选择的片段。
    model_config = ConfigDict(extra="forbid", str_strip_whitespace=True)
    action: Literal["polish", "extract", "propose"]
    text: str = Field(min_length=1, max_length=4000)


@router.post("/selection")
def preview(selection: Selection):
    return suggest(selection.text, selection.action)
