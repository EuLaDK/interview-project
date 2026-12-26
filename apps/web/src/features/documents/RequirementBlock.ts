import { Node, ReactNodeViewRenderer } from "@tiptap/react";
import RequirementNodeView from "./RequirementNodeView";

// 原子节点整体选择和删除，不把需求内容复制进文档。粘贴时仍由服务端验证项目范围。
export const RequirementBlock = Node.create({
  name: "requirementBlock",
  group: "block",
  atom: true,
  draggable: true,
  addAttributes() {
    return {
      requirementId: {
        default: null,
        parseHTML: (element) => element.getAttribute("data-requirement-id"),
      },
    };
  },
  parseHTML() {
    return [{ tag: "div[data-requirement-id]" }];
  },
  renderHTML({ node }) {
    return [
      "div",
      { "data-requirement-id": node.attrs.requirementId },
      `[${node.attrs.requirementId}]`,
    ];
  },
  addNodeView() {
    return ReactNodeViewRenderer(RequirementNodeView);
  },
});
