from pydantic import BaseModel, Field


# FastAPI 根据类型声明把 Go 发来的 JSON 转为对象，字段缺失时自动返回 422。
class Proposal(BaseModel):
    target: str = "REQ-008"
    invitation: bool = True
    proposedDescription: str = Field(min_length=1, max_length=12000)
    sources: dict[str, str]
