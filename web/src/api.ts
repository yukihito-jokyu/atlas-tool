import type {
  AddProjectProblem,
  AddProjectRequest,
  AddProjectResponse,
  ProjectItem,
  ProjectsResponse,
  VersionResponse,
} from "./api-types";

export async function fetchVersion(): Promise<VersionResponse> {
  const response = await fetch("/api/version");
  if (!response.ok) {
    throw new Error(`GET /api/version: ${response.status}`);
  }
  return response.json();
}

export async function fetchProjects(): Promise<ProjectItem[]> {
  const response = await fetch("/api/projects");
  if (!response.ok) {
    throw new Error(`GET /api/projects: ${response.status}`);
  }
  const body: ProjectsResponse = await response.json();
  return body.projects ?? [];
}

const unprocessable = 422;

// 登録できない理由は 422 で返るので、投げずに返す。ほかの失敗は投げる
export async function addProject(
  request: AddProjectRequest,
  signal?: AbortSignal,
): Promise<({ ok: true } & AddProjectResponse) | ({ ok: false } & AddProjectProblem)> {
  const response = await fetch("/api/projects", {
    method: "POST",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (response.ok) {
    const body: AddProjectResponse = await response.json();
    return { ok: true, ...body };
  }
  if (response.status === unprocessable) {
    const body: AddProjectProblem = await response.json();
    return { ok: false, ...body };
  }
  throw new Error(`POST /api/projects: ${response.status}`);
}
