// 浏览器只访问同源地址，Next.js 把请求转发到 Go，Python 的地址由 Go 管理。
export async function request<T>(
  path = "",
  body?: object,
  method = body ? "POST" : "GET",
  key = "",
): Promise<T> {
  const auth = path.startsWith("/auth/");
  const scoped =
    !auth &&
    path !== "/projects" &&
    path !== "/inbox" &&
    path !== "/model-keys" &&
    path !== "/workspaces" &&
    !path.startsWith("/workspaces/");
  const code = window.location.pathname.match(
    /^\/w\/W-\d+\/p\/(P-\d+)(?:\/|$)/,
  )?.[1];
  if (scoped && !code) throw new Error("请先选择项目");
  const response = await fetch(
    "/api/v1" + (scoped ? "/projects/" + code : "") + path,
    {
      method,
      cache: "no-store",
      body: JSON.stringify(body),
      headers: {
        "Content-Type": "application/json",
        ...(key && { "Idempotency-Key": key }),
      },
    },
  );
  const result = await response.json().catch(() => null);
  if (!auth && response.status === 401) window.location.replace("/login");
  if (!response.ok || !result)
    throw new Error(
      result?.message || "无法读取项目，请检查 Go 服务是否启动。",
    );
  return result;
}
