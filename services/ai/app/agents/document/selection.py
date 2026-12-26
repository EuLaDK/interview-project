import re


def polish(text: str) -> str:
    # 本地规则只整理空白和句末标点，避免擅自改变金额、时限、否定词和需求编号。
    text = re.sub(r"[ \t　]+", " ", text.strip())
    text = re.sub(r" +([，。！？；：])", r"\1", text)
    if text and text[-1] not in "。！？；：.!?…）】”" and re.search(r"[一-龥]", text):
        text += "。"
    return text


def suggest(text: str, action: str) -> dict:
    result = {"description": polish(text), "title": "", "acceptanceCriteria": []}
    if action != "extract":
        return result

    # 仅提取原文明确列出的验收条件。没有给出时留空，让用户在预览中补充。
    parts = re.split(r"(?:验收标准|验收条件)[：:]", text, maxsplit=1)
    description = polish(parts[0]) or polish(text)
    title = re.split(r"[，。！？；：]", description, maxsplit=1)[0].strip()
    result.update(description=description, title=(title or description)[:48])
    if len(parts) == 2 and parts[0].strip():
        result["acceptanceCriteria"] = [
            polish(line) for line in re.split(r"[；;]", parts[1]) if line.strip()
        ]
    return result
