import {
  ClipboardCheck,
  FileText,
  GitCompareArrows,
  History,
  Kanban,
  Layers,
  LayoutDashboard,
  ListChecks,
  Waypoints,
} from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { request } from "@/lib/api/client";
import { useProject } from "./ProjectLayout";

const pages = [
  ["", "项目概览", LayoutDashboard],
  ["/requirements", "需求管理", ListChecks],
  ["/tasks", "任务看板", Kanban],
  ["/documents", "项目文档", FileText],
  ["/graph", "知识图谱", Waypoints],
  ["/analyses", "影响分析", GitCompareArrows],
  ["/decisions", "决策记录", History],
  ["/acceptance", "交付验收", ClipboardCheck],
] as const;

export default function ProjectSidebar() {
  const { base, project } = useProject();
  const path = usePathname().slice(base.length);
  const pending = project.reports.filter((item) =>
    ["WAITING", "READY"].includes(item.status),
  );
  return (
    <aside>
      <strong className="brand">
        <Waypoints size={30} /> TracePlan
      </strong>
      <Link href="/projects" className="workspace">
        <Layers />
        {project.workspaceName}
      </Link>
      <nav>
        {pages.map(([route, title, Icon]) => {
          const analysis = route === "/analyses";
          const href = analysis
            ? `${base}${route}/${project.reports.at(-1)?.id || "new"}`
            : base + route;
          const active =
            path === route || (!!route && path.startsWith(route + "/"));
          return (
            <Link
              key={route}
              href={href}
              aria-current={active ? "page" : undefined}
            >
              <Icon size={18} />
              {title}
              {analysis && pending.length > 0 && (
                <small>{pending.length}</small>
              )}
            </Link>
          );
        })}
      </nav>
      <footer>
        {project.role === "Owner" && (
          <Link href={base + "/settings"}>项目设置</Link>
        )}
        <b>{project.email}</b> · {project.role}
        <button
          onClick={async () => {
            await request("/auth/logout", {});
            window.location.replace("/login");
          }}
        >
          退出登录
        </button>
      </footer>
    </aside>
  );
}
