import type {
  AddProjectProblem,
  AddProjectRequest,
  AddProjectResponse,
  AnalysisResponse,
  BranchesResponse,
  ChangedFilesResponse,
  ChangesResponse,
  CodeProblem,
  CodeResponse,
  FileDiffResponse,
  FileItem,
  FileMapResponse,
  FilesResponse,
  FunctionMapResponse,
  GitResponse,
  HotspotsResponse,
  MarkRequest,
  MarksResponse,
  NamesResponse,
  OverviewResponse,
  PackagesProblem,
  PackagesResponse,
  ProjectItem,
  ProjectsResponse,
  ReadFileRequest,
  ReadFilesResponse,
  SearchResponse,
  TourResponse,
  VersionResponse,
  WorktreeFilesResponse,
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

// 一覧は、URL から追加したプロジェクトの場所に、登録したときに直した GitHub の URL を返す。https か SSH の形のどちらかになる
export function isFromURL(location: string) {
  return location.startsWith("https://github.com/") || location.startsWith("git@github.com:");
}

// 変更の確認と注意するファイルで git を使えない理由を返す。使えるときと、わからないときは空にする
export async function fetchGitProblem(project: string): Promise<string> {
  const path = `/api/projects/${encodeURIComponent(project)}/git`;
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  const body: GitResponse = await response.json();
  return body.problem;
}

const notFound = 404;
const conflict = 409;
const unprocessable = 422;

// 登録していないプロジェクトは missing を、使える解析結果がないプロジェクトは notAnalyzed を返す
export async function fetchSaved<T>(path: string): Promise<T | "missing" | "notAnalyzed"> {
  const response = await fetch(path);
  if (response.status === notFound) {
    return "missing";
  }
  if (response.status === conflict) {
    const body: PackagesProblem = await response.json();
    if (body.problem === "notAnalyzed") {
      return "notAnalyzed";
    }
  }
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

// DIR-01。selected は、選んだパッケージの path。空なら選ばずに読む
export async function fetchPackages(project: string, selected: string) {
  const query = selected === "" ? "" : `?${new URLSearchParams({ package: selected }).toString()}`;
  return await fetchSaved<PackagesResponse>(`/api/projects/${encodeURIComponent(project)}/packages${query}`);
}

// MAP-06。file は、解析したフォルダからの相対パス
export async function fetchFileMap(project: string, file: string) {
  const query = new URLSearchParams({ file }).toString();
  return await fetchSaved<FileMapResponse>(`/api/projects/${encodeURIComponent(project)}/file-map?${query}`);
}

// 関数の図で選ぶもの。URL の条件の名前と値に合わせる。function が空なら、file の中で、file も空なら全体から選ばせる
export type FunctionChoice = { file: string; function: string; line: string };

// FUN-01、FUN-03
export async function fetchFunctionMap(project: string, choice: FunctionChoice, depth: string) {
  const query = new URLSearchParams({ ...choice, depth }).toString();
  return await fetchSaved<FunctionMapResponse>(`/api/projects/${encodeURIComponent(project)}/function-map?${query}`);
}

// HOT-01、HOT-03、HOT-06。注意度の高い順に、テスト以外のすべてのファイルを返す
export async function fetchHotspots(project: string, period: string) {
  const query = new URLSearchParams({ period }).toString();
  return await fetchSaved<HotspotsResponse>(`/api/projects/${encodeURIComponent(project)}/hotspots?${query}`);
}

// TUR-01、TUR-02。初めて読む人がファイルを読む順番を返す
export async function fetchTour(project: string) {
  return await fetchSaved<TourResponse>(`/api/projects/${encodeURIComponent(project)}/tour`);
}

function readFilesPath(project: string) {
  return `/api/projects/${encodeURIComponent(project)}/tour/read`;
}

// TUR-04、TUR-06。読む順番で読んだファイルを、読んだ順に返す
export async function fetchReadFiles(project: string): Promise<string[]> {
  const path = readFilesPath(project);
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  const body: ReadFilesResponse = await response.json();
  return body.files ?? [];
}

// 足すだけなので、送り直しても同じ記録になる
export async function saveReadFile(project: string, request: ReadFileRequest): Promise<void> {
  const path = readFilesPath(project);
  const response = await fetch(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw new Error(`PUT ${path}: ${response.status}`);
  }
}

// 登録していないときと、使える解析結果がないときは null を返す。理由は、同じ結果を読むパッケージの図が出す
export async function fetchFiles(project: string): Promise<{ files: FileItem[]; mostUsed: string } | null> {
  const path = `/api/projects/${encodeURIComponent(project)}/files`;
  const response = await fetch(path);
  if (response.status === notFound || response.status === conflict) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  const body: FilesResponse = await response.json();
  return { files: body.files ?? [], mostUsed: body.mostUsed };
}

// SCH-01。登録していないときと、使える解析結果がないときは null を返す
export async function fetchNames(project: string): Promise<NamesResponse | null> {
  const names = await fetchSaved<NamesResponse>(`/api/projects/${encodeURIComponent(project)}/names`);
  return typeof names === "string" ? null : names;
}

// SCH-01。同じ言葉のいくつもの書き方 texts の、どれかを含むコードの行を返す
export async function fetchSearch(project: string, texts: string[], signal: AbortSignal): Promise<SearchResponse> {
  const path = `/api/projects/${encodeURIComponent(project)}/search`;
  const query = new URLSearchParams(texts.map((text) => ["text", text]));
  const response = await fetch(`${path}?${query.toString()}`, { signal });
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

// DIR-03、DIR-04。登録していないときと、使える解析結果がないときは null を返す。理由は、同じ結果を読むパッケージの図が出す
export async function fetchOverview(project: string): Promise<OverviewResponse | null> {
  const path = `/api/projects/${encodeURIComponent(project)}/overview`;
  const response = await fetch(path);
  if (response.status === notFound || response.status === conflict) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

export type CodeProblemName = "missing" | "notAnalyzed" | "notInAnalysis" | "unreadable" | "tooLarge";

const codeProblems = new Set<string>(["notInAnalysis", "unreadable", "tooLarge"]);

// MAP-11。file は、解析したフォルダからの相対パス。読めない理由は、投げずに名前で返す。ほかの失敗は投げる
export async function fetchCode(project: string, file: string): Promise<CodeResponse | CodeProblemName> {
  const path = `/api/projects/${encodeURIComponent(project)}/code?${new URLSearchParams({ file }).toString()}`;
  const response = await fetch(path);
  if (response.status === notFound) {
    return "missing";
  }
  if (response.status === conflict || response.status === unprocessable) {
    const body: CodeProblem = await response.json();
    if (body.problem === "notAnalyzed" || codeProblems.has(body.problem)) {
      return body.problem as CodeProblemName;
    }
  }
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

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
  return await requestAnalysis(project, "POST");
}

// やめた後の様子を返す。解析していなければ、何もせずに今の様子を返す。登録していないプロジェクトは null を返す
export async function cancelAnalysis(project: string) {
  return await requestAnalysis(project, "POST", "/cancel");
}

async function requestChanges(project: string, method: "GET" | "POST", query = ""): Promise<ChangesResponse | null> {
  const path = `/api/projects/${encodeURIComponent(project)}/changes${query}`;
  const response = await fetch(path, { method });
  if (response.status === notFound) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`${method} ${path}: ${response.status}`);
  }
  return response.json();
}

// 比べるブランチの選び方。空なら、今いるブランチと既定のブランチにする。worktree なら、作業中の変更を確かめ、ほかは使わない
export type SelectedBranches = { branch: string; base: string; worktree: boolean };

const worktreeQuery = (worktree: boolean) => (worktree ? "1" : "");

// 選んでいないものは付けない
function queryOf(params: Record<string, string>) {
  const query = new URLSearchParams(Object.entries(params).filter(([, value]) => value !== "")).toString();
  return query === "" ? "" : `?${query}`;
}

// DIF-07、DIF-08。解析は始めない。登録していないプロジェクトは null を返す
// 作業中の変更では、taken を渡すと、今の中身でなく、そのとき比べた中身の結果を読む
export async function fetchChanges(
  project: string,
  { worktree, ...names }: SelectedBranches,
  depth: string,
  taken?: ComparedCommits,
) {
  const { baseCommit = "", headCommit = "" } = taken ?? {};
  const query = queryOf({ depth, ...names, worktree: worktreeQuery(worktree), baseCommit, headCommit });
  return await requestChanges(project, "GET", query);
}

// 変える前と後のコードの解析を頼む。登録していないプロジェクトは null を返す
export async function startChanges(project: string, { worktree, ...names }: SelectedBranches) {
  return await requestChanges(project, "POST", queryOf({ ...names, worktree: worktreeQuery(worktree) }));
}

// changes の応答の、比べた 2 つのコミット
export type ComparedCommits = { baseCommit: string; headCommit: string; worktree: boolean };

// DIF-02。まだコミットしていない変更で変わったファイルの数
export async function fetchWorktreeFiles(project: string): Promise<WorktreeFilesResponse> {
  const path = `/api/projects/${encodeURIComponent(project)}/changes/worktree`;
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

// DIF-04。解析していなくても読める
export async function fetchChangedFiles(
  project: string,
  { worktree, ...commits }: ComparedCommits,
): Promise<ChangedFilesResponse> {
  const query = queryOf({ ...commits, worktree: worktreeQuery(worktree) });
  const path = `/api/projects/${encodeURIComponent(project)}/changes/files${query}`;
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

// file は、fetchChangedFiles の path。変更にないファイルは null を返す
export async function fetchFileDiff(
  project: string,
  { worktree, ...commits }: ComparedCommits,
  file: string,
): Promise<FileDiffResponse | null> {
  const query = queryOf({ ...commits, worktree: worktreeQuery(worktree), file });
  const path = `/api/projects/${encodeURIComponent(project)}/changes/diff${query}`;
  const response = await fetch(path);
  if (response.status === notFound) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

// DIF-01。base と比べた数を付けて返す。登録していないプロジェクトは null を返す
export async function fetchBranches(project: string, base: string): Promise<BranchesResponse | null> {
  const path = `/api/projects/${encodeURIComponent(project)}/branches${queryOf({ base })}`;
  const response = await fetch(path);
  if (response.status === notFound) {
    return null;
  }
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  return response.json();
}

// DIF-10。印をまとめる単位。branch は、選んだ名前でなく、changes の応答の branch にする
export type MarkScope = { branch: string; worktree: boolean };

function marksPath(project: string, { branch, worktree }: MarkScope) {
  return `/api/projects/${encodeURIComponent(project)}/marks${queryOf({ branch, worktree: worktreeQuery(worktree) })}`;
}

// 確認した関数の fullName ごとに、確認したときの指紋を返す
export async function fetchMarks(project: string, scope: MarkScope): Promise<Map<string, string>> {
  const path = marksPath(project, scope);
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`GET ${path}: ${response.status}`);
  }
  const body: MarksResponse = await response.json();
  return new Map((body.functions ?? []).map(({ function: fullName, digest }) => [fullName, digest]));
}

// 付けるか外すかを送るので、送り直しても同じ印になる
export async function saveMark(project: string, scope: MarkScope, request: MarkRequest): Promise<void> {
  const path = marksPath(project, scope);
  const response = await fetch(path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
  });
  if (!response.ok) {
    throw new Error(`PUT ${path}: ${response.status}`);
  }
}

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

// 登録していないプロジェクトは、もう外れているので、外せたものとする。ほかの失敗は投げる
export async function removeProject(project: string): Promise<void> {
  const path = `/api/projects/${encodeURIComponent(project)}`;
  const response = await fetch(path, { method: "DELETE" });
  if (!response.ok && response.status !== notFound) {
    throw new Error(`DELETE ${path}: ${response.status}`);
  }
}
