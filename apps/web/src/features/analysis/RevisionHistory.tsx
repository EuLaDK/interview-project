import Link from "next/link";
import { useEffect, useState } from "react";
import { useProject } from "@/components/layout/ProjectLayout";
import { kinds } from "@/features/knowledge/relations";
import { request } from "@/lib/api/client";
import type { Report } from "@/types/api";

type Revision = { revision: number; createdAt: string } & (
  | { action: "PUBLISH"; report: string; versions: Record<string, number> }
  | {
      action: "CONFIRM" | "RETIRE";
      kind: keyof typeof kinds;
      source: string;
      sourceVersion: number;
      target: string;
      targetVersion: number;
    }
);

type History = {
  from: number;
  to: number;
  items: Revision[];
  incomplete: boolean;
  nextBefore: number;
};

export default function RevisionHistory({ report }: { report: Report }) {
  const { base, project } = useProject();
  const [history, setHistory] = useState<History>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [pageError, setPageError] = useState("");
  useEffect(() => {
    let active = true;
    request<History>(`/analyses/${report.id}/revisions`)
      .then((data) => {
        if (active) setHistory(data);
      })
      .catch((error) => {
        if (active) setError(error.message);
      });
    return () => {
      active = false;
    };
  }, [report.id]);
  if (error) return <p role="alert">{error}</p>;
  if (!history) return <p role="status">正在读取知识修订…</p>;
  const current = project.requirements[report.requirementId];
  const sources = new Set(report.findings.map((item) => item.sourceId));
  const targets = new Set(
    report.groups.flatMap((group) =>
      group.changes.map((change) => change.resourceId),
    ),
  );
  targets.add(report.requirementId);
  function scope(code: string) {
    if (targets.has(code)) return "执行项";
    if (sources.has(code)) return "报告依据";
    return "其他项目资料";
  }
  return (
    <article aria-label="报告失效后的修订">
      <h3>
        项目知识版本 {history.from} → {history.to}
      </h3>
      {current && current.version !== report.baseVersion && (
        <p>
          目标需求已从 v{report.baseVersion} 更新到{" "}
          <Link
            href={`${base}/requirements/${current.id}?version=${current.version}`}
          >
            v{current.version}
          </Link>
          ，请按新版内容重新提交。
        </p>
      )}
      {history.items.length > 0 && (
        <p>
          以下变动发生在本次分析读取资料之后。其他资料也可能引入新冲突，需重新核对。
        </p>
      )}
      {history.items.map((item) => (
        <div key={item.revision}>
          <small>
            修订 {item.revision} · {new Date(item.createdAt).toLocaleString()}
          </small>
          {item.action === "PUBLISH" ? (
            <>
              <p>
                <Link href={`${base}/analyses/${item.report}`}>
                  查看发布报告 · {item.report}
                </Link>
              </p>
              {Object.entries(item.versions).map(([code, version]) => (
                <p key={code}>
                  {scope(code)} ·{" "}
                  <Link
                    href={`${base}/requirements/${code}?version=${version}`}
                  >
                    {code} v{version}
                  </Link>
                </p>
              ))}
            </>
          ) : (
            <p>
              {item.action === "CONFIRM" ? "确认" : "停用"}
              {kinds[item.kind]}关系 ·{" "}
              <Link
                href={`${base}/graph?code=${item.source}&version=${item.sourceVersion}`}
              >
                {item.source} v{item.sourceVersion} → {item.target} v
                {item.targetVersion}
              </Link>
            </p>
          )}
        </div>
      ))}
      {pageError && <p role="alert">{pageError}</p>}
      {history.nextBefore > 0 ? (
        <button
          type="button"
          disabled={loading}
          onClick={async () => {
            setLoading(true);
            setPageError("");
            try {
              const page = await request<History>(
                `/analyses/${report.id}/revisions?before=${history.nextBefore}`,
              );
              const items = [...history.items, ...page.items];
              setHistory({
                ...history,
                items,
                nextBefore: page.nextBefore,
                incomplete: items.length < history.to - history.from,
              });
            } catch (error) {
              setPageError(
                error instanceof Error ? error.message : "读取修订失败，请重试",
              );
            } finally {
              setLoading(false);
            }
          }}
        >
          {loading ? "正在读取…" : "加载更早的修订"}
        </button>
      ) : (
        history.incomplete && <p>部分修订没有日志，无法还原完整历史。</p>
      )}
    </article>
  );
}
