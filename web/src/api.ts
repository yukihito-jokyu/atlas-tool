import type { ProjectItem, ProjectsResponse, VersionResponse } from "./api-types";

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
