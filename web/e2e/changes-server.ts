// 「変更の確認」（#8）の答え
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";

import type {
  BranchesResponse,
  ChangePlace,
  ChangesProgress,
  ChangesResponse,
  MarkRequest,
  UnreadablePackage,
} from "../src/api-types";
import { answerFiles } from "./diff-server";
import { answerAll } from "./function-map-helpers";

const accepted = 202;

// at は「ファイル:始まる行」、call は「呼んでいる行 呼ぶ関数」
function place(name: string, at: string, call: string): ChangePlace {
  const [file = "", line] = at.split(":");
  const [callLine, callee = ""] = call.split(" ");
  return {
    fullName: `shop-api/${name}`,
    name,
    file,
    line: Number(line),
    depth: 1,
    tested: false,
    before: false,
    calls: [{ file, line: Number(callLine), name: callee }],
    callees: [0],
    entries: [],
    digest: `digest of ${name}`,
  };
}

const deeper = 2;
// sampleChanges の places の Quote の番号
const quoteIndex = 2;
export const commitLength = 40;

// testdata/sample の applyDiscount を変えたときの答え。cmd/atlas/changes_test.go で、本物の API の答えと確かめたものと同じ
export const sampleChanges: ChangesResponse = {
  state: "analyzed",
  worktree: false,
  branch: "feature/bulk-discount",
  base: "main",
  current: true,
  commits: 3,
  last: "2026-12-07T12:00:00Z",
  baseCommit: "b".repeat(commitLength),
  headCommit: "a".repeat(commitLength),
  problem: "",
  uncommitted: false,
  files: 2,
  goFiles: 2,
  depth: 3,
  counts: { changed: 1, impacts: 5, untested: 3, entries: 2 },
  functions: [
    {
      file: "internal/order/price.go",
      functions: [{ id: 0, name: "applyDiscount", status: "modified", line: 16, oldLine: 16 }],
    },
    {
      file: "internal/order/price_test.go",
      functions: [{ id: 1, name: "TestBulkDiscount", status: "added", test: true, line: 32 }],
    },
  ],
  deeper,
  places: [
    {
      ...place("CalcTotal", "internal/order/price.go:6", "11 applyDiscount"),
      fullName: "shop-api/internal/order.CalcTotal",
      tested: true,
    },
    {
      ...place("Service.PlaceOrder", "internal/order/service.go:18", "23 CalcTotal"),
      fullName: "(*shop-api/internal/order.Service).PlaceOrder",
      depth: 2,
      tested: true,
    },
    {
      ...place("Quote", "internal/order/quote.go:38", "41 CalcTotal"),
      fullName: "shop-api/internal/order.Quote",
      depth: 2,
    },
    {
      ...place("OrderHandler.Create", "internal/handler/order.go:14", "20 Service.PlaceOrder"),
      fullName: "(*shop-api/internal/handler.OrderHandler).Create",
      depth: 3,
      callees: [1],
      entries: [0],
    },
    {
      ...place("QuoteHandler.Get", "internal/handler/quote.go:12", "22 Quote"),
      fullName: "(*shop-api/internal/handler.QuoteHandler).Get",
      depth: 3,
      callees: [quoteIndex],
      entries: [1],
    },
  ],
  entries: [
    { method: "POST", path: "/orders", file: "cmd/api/main.go", line: 18, before: false },
    { method: "GET", path: "/quotes", file: "cmd/api/main.go", line: 19, before: false },
  ],
  unread: [],
  unreadable: [],
  missing: [],
  tests: [
    { file: "internal/order/price_test.go", line: 9, name: "TestCalcTotal" },
    { file: "internal/order/price_test.go", line: 32, name: "TestBulkDiscount" },
    { file: "internal/order/service_test.go", line: 14, name: "TestPlaceOrder" },
  ],
  testCommand:
    "cd /Users/me/work/shop-api && go -C internal/order test -run '^(TestBulkDiscount|TestCalcTotal|TestPlaceOrder)$'",
  testRun: "go -C internal/order test -run '^(TestBulkDiscount|TestCalcTotal|TestPlaceOrder)$'",
};

// 今のブランチを変えた上に、まだコミットしていない変更だけを、最後のコミットと比べた答え
export function worktreeChanges(more: Partial<ChangesResponse> = {}): ChangesResponse {
  return { ...sampleChanges, ...more, worktree: true, base: "", commits: 0, last: "" };
}

// 結果のない答え
export function changesIn(state: string, more: Partial<ChangesResponse> = {}): ChangesResponse {
  const counts = { changed: 0, impacts: 0, untested: 0, entries: 0 };
  const nothing = { functions: [], deeper: 0, places: [], entries: [], tests: [], testCommand: "", testRun: "" };
  return { ...sampleChanges, state, counts, ...nothing, ...more };
}

// 解析中の答え。初めは、変える前のコードのファイルを読んでいるところ
export function changesAnalyzing(progress: Partial<ChangesProgress> = {}): ChangesResponse {
  const first = { end: "before", last: false, stage: "readFiles", percent: 0, remaining: 0 };
  return changesIn("analyzing", { progress: { ...first, ...progress } });
}

// コンパイルできないパッケージ
export function brokenIn(end: string, more: Partial<UnreadablePackage> = {}): UnreadablePackage {
  const at = { file: "internal/broken/a.go", line: 12 };
  return { package: "shop-api/internal/broken", end, reason: "syntax", ...at, ...more };
}

// 手で書いた 1 件。呼んでいる行は、関数の次の行
export function madePlace(name: string, more: Partial<ChangePlace> = {}): ChangePlace {
  return { ...place(name, "m/m.go:1", "2 Changed"), ...more };
}

export function changesOf(places: ChangePlace[], more: Partial<ChangesResponse> = {}): ChangesResponse {
  const untested = places.filter(({ tested }) => !tested).length;
  const entries = more.entries ?? [];
  const counts = { changed: 1, impacts: places.length, untested, entries: entries.length };
  return { ...sampleChanges, counts, deeper: 0, places, entries, ...more };
}

// 画面案 Fin-BranchMenu と同じブランチ
export const sampleBranches: BranchesResponse = {
  current: "feature/bulk-discount",
  base: "main",
  worktree: true,
  branches: [
    { name: "feature/bulk-discount", commits: 3, last: "2026-12-07T12:00:00Z" },
    { name: "fix/quote-rounding", commits: 1, last: "2026-12-04T12:00:00Z" },
    { name: "main", commits: 0, last: "2025-12-01T12:00:00Z" },
  ],
};

type Answer = ChangesResponse | number;

const noContent = 204;

// 覚えた印を、GET の答えの形にする
export function marksOf(marked: ReadonlyMap<string, string>) {
  return [...marked].map(([name, digest]) => ({ function: name, digest }));
}

// 送られた印を、覚えた印に入れる。付けるときは、付けたときの指紋も覚える
export function keepMark(marked: Map<string, string>, { function: name, checked, digest = "" }: MarkRequest) {
  if (checked) {
    marked.set(name, digest);
  } else {
    marked.delete(name);
  }
}

// 確認した印（#91）を、ページの中だけに覚える。開き直しても、同じページなら残る。
// 送られた印を「branch 作業中 関数 付ける」の形で記録する。failing を返す間は、保存に失敗する
export async function answerMarks(page: Page, failing: () => boolean = () => false) {
  // 関数ごとの、付けたときの指紋。Map は、足した順に並ぶ
  const saved = new Map<string, Map<string, string>>();
  const sent: string[] = [];
  await page.route("/api/projects/*/marks*", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    const scope = `${query.get("branch") ?? ""}${query.get("worktree") === "1" ? " 作業中" : ""}`;
    const marked = saved.get(scope) ?? new Map<string, string>();
    saved.set(scope, marked);
    if (route.request().method() === "GET") {
      await route.fulfill({ json: { functions: marksOf(marked) } });
      return;
    }
    const request: MarkRequest = route.request().postDataJSON();
    sent.push(`${scope} ${request.function} ${request.checked ? "付ける" : "外す"}`);
    if (failing()) {
      await route.fulfill({ status: 500 });
      return;
    }
    keepMark(marked, request);
    await route.fulfill({ status: noContent });
  });
  return { saved, sent };
}

// 頼まれた比べる先を記録する
export async function answerBranches(page: Page, found: BranchesResponse | number = sampleBranches) {
  const bases: string[] = [];
  await page.route("/api/projects/*/branches*", async (route) => {
    bases.push(new URL(route.request().url()).searchParams.get("base") ?? "");
    await route.fulfill(typeof found === "number" ? { status: found } : { json: found });
  });
  return bases;
}

function selectedIn(query: URLSearchParams) {
  const of = (name: string) => query.get(name) ?? "";
  return { branch: of("branch"), base: of("base"), worktree: of("worktree") === "1", head: of("headCommit") };
}

// 本物の atlas には解析させない。GET には get の答えを、POST には解析中と返し、頼まれた順を記録する
// 選んだブランチと比べる先があれば「GET 3 work → main」、作業中の変更なら「GET 3 作業中」のように記録する
// 前に比べた中身を読むときは、「GET 3 作業中 b a」のように、2 つのコミットの初めの 1 文字を付ける
export async function answerChanges(
  page: Page,
  get: (depth: string, selected: ReturnType<typeof selectedIn>) => Answer | Promise<Answer>,
) {
  await answerAll(page);
  await answerBranches(page);
  await answerFiles(page);
  await answerMarks(page);
  // 今年でない日付には年を付けるので、年が変わっても同じになるようにする
  await page.clock.setFixedTime("2026-12-20T12:00:00Z");
  const asked: string[] = [];
  await page.route("/api/projects/*/git", (route) => route.fulfill({ json: { problem: "" } }));
  await page.route("/api/projects/*/changes*", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    const depth = query.get("depth") ?? "";
    const selected = selectedIn(query);
    const { worktree, head } = selected;
    const taken = head === "" ? "" : ` ${query.get("baseCommit")?.charAt(0)} ${head.charAt(0)}`;
    const isPost = route.request().method() === "POST";
    const pair = selected.branch + selected.base === "" ? "" : ` ${selected.branch} → ${selected.base}`;
    asked.push(`${isPost ? "POST" : `GET ${depth}`}${pair}${worktree ? " 作業中" : ""}${taken}`);
    if (isPost) {
      await route.fulfill({ status: accepted, json: changesAnalyzing() });
      return;
    }
    const found = await get(depth, selected);
    await route.fulfill(typeof found === "number" ? { status: found } : { json: found });
  });
  return asked;
}

export const changesHash = "/#/diff?project=shop-api";
export const worktreeHash = `${changesHash}&worktree=1`;

export async function openChanges(page: Page, found: ChangesResponse = sampleChanges) {
  const asked = await answerChanges(page, () => found);
  await page.goto(changesHash);
  await expect(page.getByRole("heading", { name: "変更の確認", level: 1 })).toBeVisible();
  return asked;
}

export function changePlaces(page: Page) {
  return page.getByRole("region", { name: "確認する場所" });
}

export const sampleRows = sampleChanges.places?.length ?? 0;

export function changeRows(page: Page) {
  return changePlaces(page).getByRole("listitem");
}

export function changeCounts(page: Page) {
  return page.getByRole("list", { name: "変更の数" });
}

export function branchButton(page: Page) {
  return page.getByRole("button", { name: /^比べるブランチ /u });
}
