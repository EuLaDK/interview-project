from fastapi import APIRouter
from pydantic import BaseModel, ConfigDict

from app.workflows.acceptance import Evidence, assess

router = APIRouter()


class AcceptanceInput(BaseModel):
    model_config = ConfigDict(extra="forbid")
    # 顺序与该需求版本的验收标准一致，空项也保留，防止后续结果错位。
    criteria: list[list[list[Evidence]]]


@router.post("/acceptance/summary")
def summarize(data: AcceptanceInput):
    return [{"index": index, "signal": assess(groups)}
            for index, groups in enumerate(data.criteria)]
