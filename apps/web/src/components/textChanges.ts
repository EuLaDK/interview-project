import { diffArrays, diffLines } from "diff";

// 以用户看到的完整字符为单位，组合表情和带音标的字母不会拆成几个高亮片段。
const segmenter = new Intl.Segmenter("zh", { granularity: "grapheme" });

function characters(text: string) {
  return Array.from(segmenter.segment(text), (item) => item.segment);
}

export function textChanges(before: string, after: string) {
  // 大段重写时限制编辑距离和运算时间。超出预算按行展示，仍保留两版完整内容。
  const exact = diffArrays(characters(before), characters(after), {
    maxEditLength: 512,
    timeout: 50,
  });
  const parts = exact?.map((part) => ({
    ...part,
    value: part.value.join(""),
  })) ??
    diffLines(before, after, { maxEditLength: 256, timeout: 30 }) ?? [
      { value: before, removed: true, added: false },
      { value: after, removed: false, added: true },
    ];
  let offset = 0;
  const spans = parts
    .filter((part) => part.value)
    .map((part) => {
      const start = offset;
      offset += part.value.length;
      return { ...part, start };
    });
  return { spans, simplified: !exact };
}
