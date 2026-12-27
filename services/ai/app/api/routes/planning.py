from typing import Annotated

from fastapi import APIRouter
from pydantic import BaseModel, ConfigDict, Field

from app.agents.planning.planning import suggest_plan

router = APIRouter()


class PlanningInput(BaseModel):
    model_config = ConfigDict(extra="forbid", str_strip_whitespace=True)
    title: str = Field(min_length=1, max_length=160)
    description: str = Field(min_length=1, max_length=12000)
    criteria: list[Annotated[str, Field(min_length=1, max_length=12000)]]


@router.post("/planning")
def preview_plan(data: PlanningInput):
    return suggest_plan(data.title, data.description, data.criteria)
