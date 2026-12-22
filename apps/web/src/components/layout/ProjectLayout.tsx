"use client";

import { usePathname } from "next/navigation";
import { createContext, useContext, useEffect, useState } from "react";
import { useAnalysisProgress } from "@/hooks/useAnalysisProgress";
import { request } from "@/lib/api/client";
import type { Project } from "@/types/api";
import ProjectHeader from "./ProjectHeader";
import ProjectSidebar from "./ProjectSidebar";

const context = createContext<{
  base: string;
  project: Project;
  busy: boolean;
  run: <T>(action: () => Promise<T>) => Promise<T | undefined>;
} | null>(null);

export function useProject() {
  const value = useContext(context);
  if (!value) throw new Error("需要在项目布局内使用");
  return value;
}

export default function ProjectLayout({
  children,
  base,
}: {
  children: React.ReactNode;
  base: string;
}) {
  const [project, setProject] = useState<Project>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const path = usePathname();
  useAnalysisProgress(busy ? undefined : project, setProject, setError);
  useEffect(() => {
    setError("");
    let active = true;
    const refresh = () =>
      request<Project>()
        .then((data) => {
          if (active) setProject(data);
        })
        .catch((error) => {
          if (active) {
            setProject(undefined);
            setError(error.message);
          }
        });
    refresh();
    window.addEventListener("focus", refresh);
    return () => {
      active = false;
      window.removeEventListener("focus", refresh);
    };
  }, [path]);

  // 保存后更新所有共享视图。即使版本冲突也会拉取最新内容，编辑器仍保留本地输入。
  async function run<T>(action: () => Promise<T>) {
    setBusy(true);
    setError("");
    try {
      return await action();
    } catch (error) {
      setError((error as Error).message);
    } finally {
      await request<Project>()
        .then(setProject)
        .catch((error) => {
          setProject(undefined);
          setError(error.message);
        });
      setBusy(false);
    }
  }
  if (!project)
    return (
      <main>
        {error || "正在加载项目…"}{" "}
        {error && (
          <>
            <button onClick={() => location.reload()}>重试</button>
            <a href="/projects">我的项目</a>
          </>
        )}
      </main>
    );
  if (!base.startsWith(`/w/${project.workspace}/`))
    return (
      <main>
        项目不属于该空间。<a href="/projects">我的项目</a>
      </main>
    );
  return (
    <context.Provider value={{ base, project, busy, run }}>
      <ProjectSidebar />
      <ProjectHeader />
      <main>
        {error && <p role="alert">{error}</p>}
        {children}
      </main>
    </context.Provider>
  );
}
