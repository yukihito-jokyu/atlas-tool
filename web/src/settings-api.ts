import type { ProjectSettings } from "./api-types";

const badRequest = 400;
const notFound = 404;

// 画面が送る設定で 400 になるのは、git がブランチの名前として受けない名前だけ
export class BadBranchError extends Error {
  override name = "BadBranchError";
}

// 送った順に保存先に残るよう、プロジェクトごとに 1 つずつ送る。画面を開き直しても前の保存を待つよう、画面の外に持つ
const saving = new Map<string, Promise<void>>();

// ヘッダーは画面を移ったときしか一覧を読み直さないので、設定の画面で保存したら読み直させる（SET-05）
const savedListeners = new Set<(project: string) => void>();

export function onSettingsSaved(listener: (project: string) => void) {
  savedListeners.add(listener);
  return () => {
    savedListeners.delete(listener);
  };
}

// 送った保存がすべて終わるのを待つ。失敗は送った側が知らせるので、ここでは待ち終えるだけにする
export async function settled(project: string) {
  try {
    await saving.get(project);
  } catch {
    // 送った側が知らせる
  }
}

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

async function putSettings(project: string, settings: ProjectSettings) {
  const path = `/api/projects/${encodeURIComponent(project)}/settings`;
  const response = await fetch(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(settings),
  });
  if (response.status === badRequest) {
    throw new BadBranchError(`PUT ${path}: ${response.status}`);
  }
  if (!response.ok) {
    throw new Error(`PUT ${path}: ${response.status}`);
  }
  for (const listener of savedListeners) {
    listener(project);
  }
}

// 設定のすべてを置き換えるので、送り直しても同じ設定になる
export async function saveSettings(project: string, settings: ProjectSettings): Promise<void> {
  const sent = (async () => {
    await settled(project);
    await putSettings(project, settings);
  })();
  saving.set(project, sent);
  await sent;
}
