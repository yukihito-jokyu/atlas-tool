import type { VersionResponse } from "./api-types";

export async function fetchVersion(): Promise<VersionResponse> {
  const response = await fetch("/api/version");
  if (!response.ok) {
    throw new Error(`GET /api/version: ${response.status}`);
  }
  return response.json();
}
