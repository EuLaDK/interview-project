import { request } from "@/lib/api/client";
import type { Card } from "./types";

export const getRequirement = (id: string, version: string | null = null) =>
  request<Card>(
    "/requirements/" +
      encodeURIComponent(id) +
      (version === null ? "" : "?version=" + encodeURIComponent(version)),
  );

export function saveDraft(card: Card) {
  const { id, title, description, version, acceptanceCriteria } = card;
  const body = {
    title,
    description,
    acceptanceCriteria: acceptanceCriteria
      .map((line) => line.trim())
      .filter(Boolean),
  };
  return id
    ? request<Card>(
        "/requirements/" + id,
        { ...body, expectedVersion: version },
        "PATCH",
      )
    : request<Card>("/requirements", body);
}
