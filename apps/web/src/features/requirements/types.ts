export type Card = {
  delivery?: "CONFIRMED" | "IN_PROGRESS" | "COMPLETED";
  passed?: number;
  id: string;
  title: string;
  description: string;
  status: string;
  version: number;
  acceptanceCriteria: string[];
};

export function deliveryLabel(card: Card) {
  if (card.status === "DEPRECATED") return "已废弃";
  if (card.status === "DRAFT") return "草稿";
  if (card.delivery === "COMPLETED") return "已完成";
  if (card.delivery === "IN_PROGRESS") return "开发中";
  return "已确认";
}
