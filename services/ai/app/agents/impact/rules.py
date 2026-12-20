"""本地规则只提出风险和理由，遇到不支持的语句留给人工判断。"""

import re

from app.agents.impact.references import references
from app.schemas.impact import Proposal


def seconds(text: str) -> int | None:
    # 将复合时间转成秒，保留恰好到期和提前一秒之间的区别。
    units = {"天": 86400, "小时": 3600, "分钟": 60, "分": 60, "秒": 1}
    duration = re.search(r"(?:\d{1,7}\s*(?:天|小时|分钟|分|秒)\s*)+", text)
    if not duration:
        return None
    return sum(int(value) * units[unit] for value, unit in re.findall(
        r"(\d+)\s*(天|小时|分钟|分|秒)", duration.group()
    ))


def expiry_risk(limit: int, text: str) -> tuple[str, str] | None:
    elapsed = seconds(text)
    if elapsed is None or not re.search(r"链接|邀请", text):
        return None
    if "内有效" in text and elapsed != limit:
        return "CONFLICT", "文案承诺的有效期与提案不一致。"
    if elapsed >= limit:
        if "重发原链接" in text or "应能使用" in text:
            return "CONFLICT", "此时链接已到期，无法继续使用原链接。"
        if re.search(r"重新发送邀请|重发邀请", text) and not re.search(r"新链接|新签发|重签", text):
            return "UNCERTAIN", "重发时旧链接已经到期，是否签发新链接？"
    return None


def risk(proposed: str, text: str) -> tuple[str, str] | None:
    if "邀请链接" in proposed and re.search(r"有效期|失效", proposed):
        limit = seconds(proposed)
        if limit is not None:
            return expiry_risk(limit, text)

    # 额度需要在同一套餐、同一周期、同一计量单位下比较。
    quota = re.search(r"([\u4e00-\u9fffA-Za-z]{1,8}版)每(月|年|日)含\s*(\d+)\s*次分析", proposed)
    if quota and quota[1] in text:
        actual = re.search(rf"每{quota[2]}(?:含)?\s*(\d+)\s*次分析", text)
        if actual and int(actual[1]) != int(quota[3]):
            return "CONFLICT", f"{quota[1]}每{quota[2]}分析额度为 {quota[3]} 次，原文仍承诺 {actual[1]} 次。"

    if "登录" in proposed and "只允许" in proposed and "手机号" in proposed and "邮箱" not in proposed:
        if re.search(r"登录.{0,12}(?:仅接受|只支持|只允许)邮箱", text):
            return "CONFLICT", "手机号登录与仅接受邮箱的登录入口不兼容。"
    if re.search(r"发布.{0,6}管理员确认", proposed) and "发布" in text:
        if re.search(r"角色.{0,6}(?:未确定|待定|未明确)", text):
            return "UNCERTAIN", "该发布入口允许哪些角色操作，是否经过管理员确认？"
        if re.search(r"普通成员.{0,6}直接发布", text):
            return "CONFLICT", "普通成员直接发布会跳过管理员确认。"
    return None


def inspect_proposal(proposal: Proposal) -> list[dict[str, str]]:
    # 一个来源最多出现一次。明确的业务风险比单纯的引用关系更值得优先提示。
    findings = {item["sourceId"]: item for item in references(proposal)}
    for code, text in proposal.sources.items():
        result = risk(proposal.proposedDescription, text)
        if result:
            kind, reason = result
            findings[code] = {"sourceId": code, "kind": kind, "quote": text, "reason": reason}
    return [findings[code] for code in sorted(findings)]
