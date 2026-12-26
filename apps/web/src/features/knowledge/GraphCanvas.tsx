import {
  Background,
  Controls,
  type Edge,
  MarkerType,
  type Node,
  Position,
  ReactFlow,
} from "@xyflow/react";
import type { Card } from "@/features/requirements/types";
import type { Neighbor } from "./relations";
import "@xyflow/react/style.css";
import "./graph.css";

const colors: Record<Neighbor["status"], string> = {
  有效: "#24735b",
  历史: "#697785",
  待复核: "#ac690b",
  新增: "#1873b5",
  保留: "#24735b",
  可能失效: "#b3453a",
};

export default function GraphCanvas({
  card,
  items,
  selected,
  onSelect,
}: {
  card: Card;
  items: Neighbor[];
  selected: string;
  onSelect: (id: string) => void;
}) {
  const center = "center";
  const handles = {
    targetPosition: Position.Left,
    sourcePosition: Position.Right,
  };
  const nodes: Node[] = [
    {
      id: center,
      ...handles,
      position: { x: 0, y: 0 },
      className: "graph-center",
      data: { label: `${card.id} v${card.version} · ${card.title}` },
    },
  ];
  const edges: Edge[] = [];
  // 左列指向中心，中心指向右列。只显示一跳，点击相邻需求可切换中心继续追溯。
  for (const incoming of [true, false]) {
    const column = items.filter((item) => item.incoming === incoming);
    column.forEach((item, index) => {
      const color = colors[item.status];
      nodes.push({
        id: item.id,
        ...handles,
        position: {
          x: incoming ? -365 : 365,
          y: (index - (column.length - 1) / 2) * 108,
        },
        style: { borderColor: color },
        className: item.id === selected ? "graph-selected" : "",
        data: {
          label: (
            <>
              <b style={{ color }}>{item.status}</b>
              <div>{item.title}</div>
            </>
          ),
        },
      });
      edges.push({
        id: item.id,
        source: incoming ? item.id : center,
        target: incoming ? center : item.id,
        label: item.label,
        markerEnd: { type: MarkerType.ArrowClosed, color },
        style: {
          stroke: color,
          strokeWidth: item.id === selected ? 3 : 1.5,
          strokeDasharray: ["有效", "保留"].includes(item.status)
            ? "none"
            : "6 4",
        },
      });
    });
  }
  return (
    <div className="knowledge-canvas">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        fitView
        fitViewOptions={{ padding: 0.1, maxZoom: 1.15 }}
        minZoom={0.1}
        nodesDraggable={false}
        nodesConnectable={false}
        deleteKeyCode={null}
        onNodeClick={(_, node) => onSelect(node.id)}
        onEdgeClick={(_, edge) => onSelect(edge.id)}
      >
        <Background gap={18} />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}
