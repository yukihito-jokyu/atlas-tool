import type { AnalysisResponse } from "./api-types";
import { settled } from "./settings-api";

const notFound = 404;

async function requestAnalysis(project: string, method: "GET" | "POST", action = ""): Promise<AnalysisResponse | null> {
  const path = `/api/projects/${encodeURIComponent(project)}/analysis${action}`;
  const response = await fetch(path, { method });
  if (response.status === notFound) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`${method} ${path}: ${response.status}`);
  }
  return response.json();
}

// 登録していないプロジェクトは null を返す
export async function readAnalysis(project: string) {
  return await requestAnalysis(project, "GET");
}

// 解析が動いていれば、新しく始めずに、その様子を返す。登録していないプロジェクトは null を返す
export async function startAnalysis(project: string) {
  // 設定の保存を待たずに頼むと、前の設定で解析する
  await settled(project);
  return await requestAnalysis(project, "POST");
}

// やめた後の様子を返す。解析していなければ、何もせずに今の様子を返す。登録していないプロジェクトは null を返す
export async function cancelAnalysis(project: string) {
  return await requestAnalysis(project, "POST", "/cancel");
}
