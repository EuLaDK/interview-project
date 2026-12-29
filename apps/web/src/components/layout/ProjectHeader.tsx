import { Box, Search } from "lucide-react";
import Link from "next/link";
import AssistantPanel from "@/features/chat/AssistantPanel";
import { useProject } from "./ProjectLayout";

export default function ProjectHeader() {
  const { base, project } = useProject();
  return (
    <header>
      <Link href="/projects">
        <Box size={17} />
        切换项目
      </Link>
      <Link className="push" href={base + "/requirements"}>
        <Search size={16} /> 搜索需求
      </Link>
      {/* 文档撤权或改版后清除已经打开的私人检索结果。 */}
      <AssistantPanel
        key={JSON.stringify([
          base,
          project.email,
          project.role,
          project.inherited,
          project.documents.map((d) => [d.id, d.version]),
          Object.values(project.requirements).map((card) => [
            card.id,
            card.version,
          ]),
        ])}
      />
    </header>
  );
}
