import type { ProjectSettings } from "./api-types";

const notFound = 404;

// SET-03。登録していないプロジェクトは null を返す
export async function fetchSettings(project: string): Promise<ProjectSettings | null> {
  const path = `/api/projects/${encodeURIComponent(project)}/settings`;
  const response = await fetch(path);
  if (response.status === notFound) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

// 設定のすべてを置き換えるので、送り直しても同じ設定になる
export async function saveSettings(project: string, settings: ProjectSettings): Promise<void> {
  const path = `/api/projects/${encodeURIComponent(project)}/settings`;
  const response = await fetch(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(settings),
  });
  if (!response.ok) {
    throw new Error(`PUT ${path}: ${response.status}`);
  }
}
