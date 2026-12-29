import { request } from "@/lib/api/client";

// 只对没有收到响应的审批请求重试一次。服务端返回的权限、版本和业务错误直接交给页面。
async function decide(path: string, body: object, key: string) {
  const page = window.location.pathname;
  try {
    return await request(path, body, "POST", key);
  } catch (error) {
    if (!(error instanceof TypeError) || window.location.pathname !== page)
      throw error;
    try {
      return await request(path, body, "POST", key);
    } catch (retry) {
      if (!(retry instanceof TypeError)) throw retry;
      throw new Error("未收到审批回执，请在网络恢复后查看此报告的决策记录。");
    }
  }
}

export function approveGroup(
  id: string,
  group: string,
  expectedVersion: number,
) {
  // 同一组同一版本始终使用相同的幂等键，网络断开后重试不会重复发布。
  return decide(
    `/analyses/${id}/groups/${group}/approve`,
    { expectedVersion },
    `${id}-${group}-${expectedVersion}`,
  );
}

export function returnGroup(
  id: string,
  group: string,
  expectedVersion: number,
  reason: string,
) {
  return decide(
    `/analyses/${id}/groups/${group}/reject`,
    { expectedVersion, reason },
    `${id}-${group}-return-${expectedVersion}`,
  );
}
