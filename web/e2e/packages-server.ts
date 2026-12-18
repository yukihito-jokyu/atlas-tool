import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { PackagesResponse } from "../src/api-types";

// testdata/sample を解析した答え。影響は expected.json の packageImpacts にある、1 つのパッケージから段の上限なくたどったものを使う
export function samplePackages(selected: string): PackagesResponse {
  const known = expected.packages.some((pkg) => pkg.path === selected);
  const impact = expected.packageImpacts.find((c) => c.limit === 0 && c.from.length === 1 && c.from[0] === selected);
  return {
    packages: expected.packages.map(({ path, dir, files, functions, testFiles, testImports }) => ({
      path,
      dir,
      files,
      functions,
      testFiles,
      // 外部テストパッケージは、確かめる相手を import するので、testImports に自分が入る
      testImports: testImports.filter((to) => to !== path),
    })),
    imports: expected.packages.flatMap((pkg) => pkg.imports.map((to) => ({ from: pkg.path, to }))),
    selected: known ? selected : "",
    impacts: impact?.impacts.map(({ name, depth }) => ({ path: name, depth })) ?? [],
  };
}

// 本物の atlas には、解析結果を読ませない。どのプロジェクトにも、サンプルの図を返す
export async function answerPackages(page: Page) {
  const asked: string[] = [];
  await page.route("/api/projects/*/packages*", async (route) => {
    const selected = new URL(route.request().url()).searchParams.get("package") ?? "";
    asked.push(selected);
    await route.fulfill({ json: samplePackages(selected) });
  });
  return asked;
}
