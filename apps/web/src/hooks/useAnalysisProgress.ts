import { useEffect } from "react";
import { request } from "@/lib/api/client";
import type { Project } from "@/types/api";

export function useAnalysisProgress(
  project: Project | undefined,
  update: (data: Project) => void,
  onError: (message: string) => void,
  latest: { current: number },
) {
  useEffect(() => {
    if (
      !project?.reports.some((report) =>
        ["QUEUED", "RUNNING"].includes(report.status),
      )
    )
      return;
    // 每次收到结果再安排下一次查询。组件卸载后丢弃旧结果，避免覆盖新页面。
    let active = true;
    const timeout = setTimeout(() => {
      const serial = latest.current;
      request<Project>()
        .then((data) => {
          if (active && serial === latest.current) update(data);
        })
        .catch((error) => {
          if (active && serial === latest.current)
            onError(error.message + " 请刷新页面恢复进度。");
        });
    }, 1000);
    return () => {
      active = false;
      clearTimeout(timeout);
    };
  }, [project, update, onError, latest]);
}
