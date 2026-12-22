import { request } from "@/lib/api/client";

export function approveGroup(id: string, expectedVersion: number) {
  // 同一组同一版本始终使用相同的幂等键，网络断开后重试不会重复发布。
  return request(
    `/analyses/${id}/groups/G-1/approve`,
    { expectedVersion },
    "POST",
    `${id}-G-1-${expectedVersion}`,
  );
}

export function returnGroup(
  id: string,
  expectedVersion: number,
  reason: string,
) {
  return request(
    `/analyses/${id}/groups/G-1/reject`,
    { expectedVersion, reason },
    "POST",
    `${id}-G-1-return-${expectedVersion}`,
  );
}
