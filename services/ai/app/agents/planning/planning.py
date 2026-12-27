def task_title(prefix: str, text: str) -> str:
    # 标题用于快速浏览，完整的验收原文仍由 Go 按来源序号提供。
    title = prefix + " · " + " ".join(text.split())
    return title if len(title) <= 160 else title[:159] + "…"


def check_type(text: str) -> str:
    if any(word in text for word in ("无权", "权限", "越权", "仅限", "仅允许")):
        return "验证权限"
    if any(word in text for word in ("超限", "过期", "上限", "下限", "超过", "最多", "至少")):
        return "验证边界"
    if any(word in text for word in ("异常", "失败", "错误", "重试", "断网", "超时")):
        return "验证异常处理"
    return "验证功能"


def suggest_plan(title: str, description: str, criteria: list[str]) -> dict:
    # 每条标准都要能回到自己的原文。没有标准时用需求描述提示人工验证。
    sources = criteria or [description]
    checks = [
        {"index": index, "title": task_title(check_type(text), text)}
        for index, text in enumerate(sources)
    ]
    return {"implementation": task_title("实施", title), "checks": checks}
