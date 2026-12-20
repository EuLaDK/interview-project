from app.schemas.impact import Proposal


def references(proposal: Proposal) -> list[dict[str, str]]:
    """只检查双向显式引用。没有模型时，不能把关键词相同当成业务冲突。"""
    findings = []
    for code, text in sorted(proposal.sources.items()):
        incoming = f"[{proposal.target}]" in text
        outgoing = f"[{code}]" in proposal.proposedDescription
        if incoming or outgoing:
            # 即使双方互引也只返回一条依据。版本号由持有数据库的 Go 服务核对并补齐。
            findings.append({
                "sourceId": code,
                "kind": "REFERENCE",
                "quote": text,
                "reason": "双方互相引用" if incoming and outgoing else (
                    "该需求引用了本次修改的需求" if incoming else "提案引用了该需求"
                ),
            })
    return findings
