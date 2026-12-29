import assert from "node:assert/strict";
import test from "node:test";
import { neighbors } from "../apps/web/src/features/knowledge/relations.ts";

const card = (id, description) => ({ id, description, version: 1, title: id, status: "CONFIRMED" });
const center = card("REQ-008", "[REQ-012]");
const mail = card("REQ-012", "[REQ-008]");
const project = {
  requirements: { [center.id]: center, [mail.id]: mail },
  history: [], tasks: [], reports: [],
};
const edge = (source, target, id) => ({
  source, target, id, sourceVersion: 1, targetVersion: 1,
  confirmed: true, origin: "REFERENCE", kind: "DEPENDS",
});
const out = edge(center.id, mail.id, 1);
const incoming = edge(mail.id, center.id, 2);
const graph = { currentVersion: 1, documents: [], relations: [out, incoming] };

test("废弃后双向依赖均失效，提示核对文档，不把原文引用当成新增",()=>{
  const retire={id:"A-4",retireReason:"旧版已停用",proposedDescription:center.description,
    findings:[],groups:[{changes:[{resourceId:center.id,after:center.description}]}]}
  const docs=[{id:11,title:"手册",version:2}]
  const items=neighbors(center,{...graph,documents:docs},project,retire)
  assert.deepEqual(items.map(item=>item.status),["可能失效","可能失效","可能失效"])
  assert.deepEqual(neighbors(center,{...graph,relations:[]},project,retire),[])
})
const preview = (after, proposedDescription = center.description) => ({
  id: "A-3", proposedDescription, findings: [],
  groups: [{ changes: [{ resourceId: center.id, after: proposedDescription },
    { resourceId: mail.id, after }] }],
});

test("同组变更分别核对双向引用，原图仍有效", () => {
  const result = neighbors(center, graph, project, preview("独立规则"));
  assert.deepEqual(result.map(item => item.status), ["保留", "可能失效", "新增"]);
  assert.equal(result[2].label, "来源");
  assert.equal(result[2].path, "/analyses/A-3");
  assert.deepEqual(neighbors(center, graph, project).map(item => item.status), ["有效", "有效"]);
});

test("新增双向引用各显示一次，保留独立的同组发布依据", () => {
  const items = neighbors(center, { ...graph, relations: [] }, project, preview("[REQ-008] [REQ-008]"));
  assert.deepEqual(items.map(item => [item.label, item.incoming]), [["依赖", false], ["依赖", true], ["来源", true]]);
  assert.equal(new Set(items.map(item => item.id)).size, 3);
});

test("旧审批边和示例不会自动沿用，未确认关系仍待复核", () => {
  const relations = ["EXAMPLE", "REVIEW", "MANUAL"].map((origin, id) =>
    ({ ...incoming, id, origin, confirmed: origin !== "MANUAL" }));
  const items = neighbors(center, { ...graph, relations }, project, preview("无引用", "无引用"));
  assert.deepEqual(items.map(item => item.status), ["可能失效", "可能失效", "待复核", "新增"]);
});
