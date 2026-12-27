from typing import Literal

from pydantic import BaseModel, ConfigDict


class Evidence(BaseModel):
    # 只需要本轮各类证据的最新结果。成员身份、仓库地址和备注不参与规则判断。
    model_config = ConfigDict(extra="forbid")
    kind: Literal["CODE", "TEST", "CI", "MANUAL"]
    outcome: Literal["", "UNKNOWN", "SUCCESS", "FAILURE"]


def assess(groups: list[list[Evidence]]) -> str:
    """逐个 PR 检查覆盖情况。结果是证据提示，无法代替负责人签字。"""
    records = [entry for group in groups for entry in group]
    if not records:
        return "EMPTY"
    # 先扫描所有分组，避免一个 PR 的成功掩盖另一处失败或待确认结果。
    if any(entry.outcome == "FAILURE" for entry in records):
        return "FAILED_CHECK"
    if all(entry.kind == "CI" for entry in records):
        return "CI_ONLY"
    if any(entry.kind != "CODE" and entry.outcome != "SUCCESS" for entry in records):
        return "UNCERTAIN"
    if any(entry.kind == "MANUAL" for entry in records):
        return "MANUAL_REVIEW"
    if all(any(entry.kind == "TEST" for entry in group) for group in groups):
        return "TESTED"
    if any(entry.kind == "TEST" for entry in records):
        return "PARTIAL"
    return "CODE_ONLY"
