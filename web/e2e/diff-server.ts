// 「変更の確認」の、変更したファイルと差分（#87）の答え
import type { Page } from "@playwright/test";

import type { ChangedFileItem, DiffLine, FileDiffResponse } from "../src/api-types";

const notFound = 404;

export function changedFile(path: string, more: Partial<ChangedFileItem> = {}): ChangedFileItem {
  return { path, oldPath: "", status: "modified", binary: false, submodule: false, added: 1, deleted: 0, ...more };
}

// 「-text」は消した行、「+text」は足した行、ほかは変わっていない行。// から後ろはコメントにする
export function diffLine(text: string, more: Partial<DiffLine> = {}): DiffLine {
  const kind = { "-": "deleted", "+": "added" }[text.charAt(0)] ?? "same";
  const body = text.slice(1);
  const at = body.indexOf("//");
  const parts =
    at === -1
      ? [{ text: body, kind: "" }]
      : [
          { text: body.slice(0, at), kind: "" },
          { text: body.slice(at), kind: "comment" },
        ];
  return { kind, tokens: parts.filter((token) => token.text !== ""), ...more };
}

export function fileDiff(lines: DiffLine[], more: Partial<FileDiffResponse> = {}): FileDiffResponse {
  const hunks = lines.length === 0 ? [] : [{ old: 1, new: 1, lines }];
  return { before: "file", after: "file", hunks, omitted: 0, replaced: false, ...more };
}

const price = "internal/order/price.go";
export const priceTest = "internal/order/price_test.go";

export const sampleFiles = [changedFile(price, { added: 3, deleted: 3 }), changedFile(priceTest, { added: 12 })];

// testdata/sample の applyDiscount を変えたときの差分。cmd/atlas/changes_test.go で、本物の API の答えと確かめたものと同じ
const priceDiff = fileDiff([], {
  hunks: [
    {
      old: 12,
      new: 12,
      lines: [
        " \treturn sum * 110 / 100",
        " }",
        " ",
        "-// applyDiscount は5点以上で5%引きにする。",
        "+// applyDiscount は10点以上で10%引きにする。",
        " func applyDiscount(sum, n int) int {",
        "-\tif n >= 5 {",
        "-\t\treturn sum * 95 / 100",
        "+\tif n >= 10 {",
        "+\t\treturn sum * 90 / 100",
        " \t}",
        " \treturn sum",
        " }",
      ].map((line) => diffLine(line)),
    },
  ],
});

const testDiff = fileDiff([], {
  hunks: [{ old: 28, new: 28, lines: [" \t\t})", " \t}", " }", "+"].map((line) => diffLine(line)) }],
});

export const sampleDiffs: Record<string, FileDiffResponse> = { [price]: priceDiff, [priceTest]: testDiff };

type Files = ChangedFileItem[] | number | { problem: string };
type Diff = FileDiffResponse | number;

// 頼まれた順に、「files <比べる先> <ブランチ>」と「diff <ファイル>」を記録する。コミットは初めの 1 文字で表す
export async function answerFiles(
  page: Page,
  files: (head: string) => Files | Promise<Files> = () => sampleFiles,
  diff: (file: string, head: string) => Diff | Promise<Diff> = (file) => sampleDiffs[file] ?? notFound,
) {
  const asked: string[] = [];
  await page.route("/api/projects/*/changes/worktree", (route) =>
    route.fulfill({ json: { problem: "", files: sampleFiles.length } }),
  );
  await page.route(/\/api\/projects\/[^/]+\/changes\/(?:files|diff)\?/u, async (route) => {
    const url = new URL(route.request().url());
    const head = url.searchParams.get("headCommit") ?? "";
    const worktree = url.searchParams.get("worktree") === "1" ? " 作業中" : "";
    let found: Files | Diff = notFound;
    if (url.pathname.endsWith("/files")) {
      asked.push(`files ${url.searchParams.get("baseCommit")?.charAt(0)} ${head.charAt(0)}${worktree}`);
      found = await files(head);
    } else {
      const file = url.searchParams.get("file") ?? "";
      asked.push(`diff ${file}${worktree}`);
      found = await diff(file, head);
    }
    if (typeof found === "number") {
      await route.fulfill({ status: found });
    } else if (Array.isArray(found)) {
      await route.fulfill({ json: { problem: "", files: found } });
    } else {
      await route.fulfill({ json: "problem" in found ? { ...found, files: [] } : found });
    }
  });
  return asked;
}

export function diffPane(page: Page) {
  return page.getByRole("region", { name: "変更の差分" });
}

export function fileRows(page: Page) {
  return diffPane(page).getByRole("treeitem");
}

export function diffRows(page: Page) {
  return diffPane(page).getByRole("group", { name: "差分の行" }).getByRole("listitem");
}
