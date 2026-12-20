import re

from app.schemas.impact import Proposal


def analyze(proposal: Proposal):
    # fullmatch 要求整句话符合模板，避免忽略后半句额外的业务条件。括号捕获小时数。
    match = re.fullmatch(r"(?:新发)?邀请链接(?:的)?有效期(?:为|改为)?\s*([1-9]\d?)\s*小时[。.]?", proposal.proposedDescription.strip())
    if not match or int(match[1]) > 48:
        raise ValueError("模拟模式支持新发邀请链接有效期为 1 至 48 小时。")
    hours = int(match[1])
    findings = []
    # 只在已知业务关系中匹配原文，避免把同样写了“7 天”的项目周报当作冲突。
    for code, text in proposal.sources.items():
        kind = "CONFLICT"
        if code == "REQ-012":
            current = re.search(r"(\d+) (天|小时)内有效", text)
            if not current:
                raise ValueError("邮件模板缺少当前时限。")
            # 先统一单位。后续审批可能是 12 小时改成 24 小时，不能一直按缩短处理。
            old_hours = int(current[1]) * (24 if current[2] == "天" else 1)
            if old_hours == hours:
                raise ValueError("提议的有效期与当前规则相同。")
            direction = "延长" if hours > old_hours else "缩短"
            reason = f"有效期将从 {current[1]} {current[2]}{direction}到 {hours} 小时，邮件仍承诺旧时限。"
            after = text.replace(current[0], f"{hours} 小时内有效")
        elif code in ("REQ-015", "REQ-018") and "新链接" in text:
            kind = "CLARIFIED"
            reason = f"原链接 {hours} 小时后失效，现行重发规则已要求生成新链接。"
            after = text
        elif code == "REQ-015" and "重发原链接" in text:
            reason = f"原链接在 {hours} 小时后失效，48 小时后重发时已过期。"
            after = text.replace("重发原链接", "生成并发送新链接")
        elif code == "REQ-018" and "重新发送邀请" in text:
            kind = "UNCERTAIN"
            reason = "72 小时后管理员重新发送邀请时，是否生成新链接？"
            after = text.rstrip("。") + "，每次重发时都生成新链接。"
        else:
            continue
        # quote 用于回查原文，after 只是建议。是否写入正式需求由 Go 在用户审批后决定。
        findings.append(dict(sourceId=code, quote=text, reason=reason, after=after, kind=kind))
    return findings
