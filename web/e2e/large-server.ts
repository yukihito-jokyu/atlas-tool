import type { Page } from "@playwright/test";

import type { FileMapResponse, PackageItem, PackagesResponse } from "../src/api-types";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

export const core = "m/internal/core";
export const coreFile = "internal/core/core.go";
const flowCount = 8;
const flowImports = 3;
const depCount = 11;
const testedCount = 4;
const digits = 3;

function numbered(prefix: string, count: number) {
  return Array.from({ length: count }, (_, i) => `${prefix}${String(i).padStart(digits, "0")}`);
}

function packageOf(path: string, tested: boolean): PackageItem {
  return {
    path,
    dir: path.slice("m/".length),
    // 箱の 1 行に入らない数
    files: 142,
    functions: 1204,
    testFiles: tested ? 1 : 0,
    testImports: tested && path !== core ? [core] : [],
  };
}

export function servicePath(i: number) {
  return `m/internal/very_long_area_name/svc${String(i).padStart(digits, "0")}`;
}

// core を services 個のパッケージが使い、その先に 8 個の flow があり、core は 11 個の dep を使う。
// テストは、core と、初めの 4 つの svc が core を確かめる。lone は、どこにもつながらない
export function largePackages(services: number, lone: number, selected = ""): PackagesResponse {
  const svcs = Array.from({ length: services }, (_, i) => servicePath(i));
  const flows = numbered("m/internal/flow", flowCount);
  const deps = numbered("m/internal/dep", depCount);
  const imports = [
    ...svcs.map((from) => ({ from, to: core })),
    ...deps.map((to) => ({ from: core, to })),
    ...flows.flatMap((from, i) =>
      Array.from({ length: flowImports }, (_, k) => ({ from, to: svcs[(i * flowImports + k) % services] ?? core })),
    ),
  ];
  const depths = new Map([[selected, 0]]);
  for (const [path, depth] of depths) {
    for (const { from, to } of imports) {
      if (to === path && !depths.has(from)) {
        depths.set(from, depth + 1);
      }
    }
  }
  const packages = [core, ...svcs, ...flows, ...deps, ...numbered("m/lone/l", lone)]
    .toSorted()
    .map((path) => packageOf(path, path === core || svcs.slice(0, testedCount).includes(path)));
  const known = packages.some(({ path }) => path === selected);
  return {
    packages,
    imports,
    selected: known ? selected : "",
    impacts: [...depths].filter(([, depth]) => depth > 0).map(([path, depth]) => ({ path, depth })),
  };
}

export async function openLarge(page: Page, { services = 19, lone = 0, params = {} }) {
  await answer(page);
  await answerPackages(page);
  await page.route("/api/projects/*/packages*", (route) =>
    route.fulfill({
      json: largePackages(services, lone, new URL(route.request().url()).searchParams.get("package") ?? ""),
    }),
  );
  await page.goto(`/#/graph?${new URLSearchParams({ project: "shop-api", ...params }).toString()}`);
}

export function userFile(i: number) {
  return `internal/handler/very_long_handler_file_name_${String(i).padStart(digits, "0")}.go`;
}

// coreFile を、users 個のファイルと 2 個のテストが使う。ほかのファイルには前後がない
export function largeFileMap(users: number, file: string): FileMapResponse {
  if (file !== coreFile) {
    return { selected: file, selectedTest: false, users: [], used: [{ path: coreFile, test: false }] };
  }
  const direct = (path: string, test: boolean) => ({ path, test, depth: 1, links: [coreFile], functions: ["Use"] });
  return {
    selected: coreFile,
    selectedTest: false,
    users: [
      direct("internal/core/core_test.go", true),
      direct("internal/core/more_test.go", true),
      ...Array.from({ length: users }, (_, i) => direct(userFile(i), false)),
    ],
    used: [],
  };
}
