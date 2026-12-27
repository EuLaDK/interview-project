import re


def topic(goal: str, rule: str) -> tuple[str, str, str]:
    # 只用明确出现的业务词选择追问，不把示例里的数值当作用户决定。
    context = goal + " " + rule
    if "邀请" in context:
        return ("邀请", "说明谁可以邀请、人数上限或链接有效期。", "用一次超限或过期的邀请，说明用户应看到什么。")
    if "导出" in context:
        return ("导出", "说明允许导出的人员、数据范围或文件格式。", "用一次越权导出或空数据导出，说明预期结果。")
    if any(word in context for word in ("登录", "验证码", "密码")):
        return ("登录", "说明哪些账号能登录，以及连续失败时的限制。", "说明达到失败次数上限后的系统行为。")
    if any(word in context for word in ("审批", "发布", "权限")):
        return ("权限", "说明哪些角色能执行操作，以及适用条件。", "用一个权限不足的账号验证操作结果。")
    return ("", "写清适用条件、限制和例外。", "给出一个可以复现的操作和结果。")


def guide(goal: str, rule: str, test: str) -> dict:
    # 按缺失项追问，允许从已保存的任一步继续，也允许返回修改此前答案。
    if not goal:
        return {"field": "goal", "question": "谁想完成什么事？", "hint": "用一句话描述角色和目标，例如项目管理员批量邀请成员。"}
    subject, rule_hint, test_hint = topic(goal, rule)
    if not rule:
        question = f"{subject}需要遵守什么规则？" if subject else "需要遵守什么规则？"
        return {"field": "rule", "question": question, "hint": rule_hint}
    if not test:
        limit = re.search(r"(?:最多|不超过|上限为?)\s*(\d{1,6})\s*(人|次|条|个|份)", rule)
        if limit:
            count, unit = limit.groups()
            test_hint = f"分别尝试 {count} {unit}和 {int(count) + 1} {unit}，写出两次的预期结果。"
        return {"field": "test", "question": "怎样证明功能符合预期？", "hint": test_hint}
    # 摘要只重组已给出的事实，决策原因由用户核对并补充。
    decision = f"为实现「{goal}」，采用以下规则。{rule}"
    return {"field": "preview", "preview": {"title": goal, "description": rule,
            "criterion": test, "decision": decision if len(decision) <= 12000 else rule}}
