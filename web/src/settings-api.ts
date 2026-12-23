import type { ProjectSettings } from "./api-types";

const notFound = 404;

// SET-03。登録していないプロジェクトは null を返す
export async function fetchSettings(project: string): Promise<ProjectSettings | null> {
  await settled(project);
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

// 送った順に保存先に残るよう、プロジェクトごとに 1 つずつ送る。画面を開き直しても前の保存を待つよう、画面の外に持つ
const saving = new Map<string, Promise<void>>();

// 送った保存がすべて終わるのを待つ。失敗しても待ち終える
export async function settled(project: string) {
  await saving.get(project)?.catch(() => undefined);
}

// 設定のすべてを置き換えるので、送り直しても同じ設定になる
export async function saveSettings(project: string, settings: ProjectSettings): Promise<void> {
  const sent = settled(project).then(async () => {
    await putSettings(project, settings);
  });
  saving.set(project, sent);
  await sent;
}

async function putSettings(project: string, settings: ProjectSettings) {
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
