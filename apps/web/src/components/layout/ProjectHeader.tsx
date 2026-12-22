import { Box, Search } from "lucide-react";
import Link from "next/link";
import AssistantPanel from "@/features/chat/AssistantPanel";
import { useProject } from "./ProjectLayout";

export default function ProjectHeader() {
  const { base } = useProject();
  return (
    <header>
      <Link href="/projects">
        <Box size={17} />
        切换项目
      </Link>
      <Link className="push" href={base + "/requirements"}>
        <Search size={16} /> 搜索需求
      </Link>
      <AssistantPanel />
    </header>
  );
}
