// REP-02。PR に貼る報告の、含める内容（#94）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ChangesResponse, FileDiffResponse } from "../src/api-types";
import { answerChanges, sampleChanges } from "./changes-server";
import { answerFiles, diffLine, fileDiff, sampleDiffs } from "./diff-server";
import { copyReport, draft, openReport, reportHash, sampleReport } from "./report-server";

// ヘッドレスの Chromium のクリップボードは、ブラウザの中だけにあり、利用者のものを変えない
test.use({ permissions: ["clipboard-read", "clipboard-write"] });

const manyFiles = 4;
const manyLines = 40;
const longLine = 300;
// 抜粋の 1 行の長さと、30 行のうち @@ の行と前の 7 行を除いた、出す行の数
const lineWidth = 200;
const shownSame = 22;
const notFound = 404;
const serverError = 500;

const untested = "\n\nテストがない 3 か所（3 段まで）は、手で動かして確かめてください。\n";
const entries = "### 届く入口 2 件\n\n- `POST /orders`\n- `GET /quotes`\n\n";

// diff-server.ts の price.go の差分と同じもの
const priceExcerpt = `### コードの抜粋

\`internal/order/price.go\`

\`\`\`diff
@@ -12,10 +12,10 @@
 	return sum * 110 / 100
 }
${" "}
-// applyDiscount は5点以上で5%引きにする。
+// applyDiscount は10点以上で10%引きにする。
 func applyDiscount(sum, n int) int {
-	if n >= 5 {
-		return sum * 95 / 100
+	if n >= 10 {
+		return sum * 90 / 100
 	}
 	return sum
 }
\`\`\`

`;

function switchOf(page: Page, name: string) {
  return page.getByRole("group", { name: "含める内容" }).getByRole("switch", { name });
}

// 差分の答えを変えて開く。左の差分の欄も、同じ答えを読む
async function openWithDiff(
  page: Page,
  found: ChangesResponse,
  diff: (file: string) => FileDiffResponse | number | Promise<FileDiffResponse | number>,
) {
  await answerChanges(page, () => found);
  const asked = await answerFiles(page, undefined, diff);
  await page.goto(reportHash);
  await expect(draft(page)).toBeVisible();
  return asked;
}

function hashParams(page: Page) {
  return new URL(new URL(page.url()).hash.slice(1), "http://x").searchParams;
}

test("初めは画面案のとおり、テストの有無と届く入口を含め、コードの抜粋は含めない", async ({ page }) => {
  await openReport(page, sampleChanges);

  await expect(switchOf(page, "テストの有無")).toBeChecked();
  await expect(switchOf(page, "届く入口")).toBeChecked();
  await expect(switchOf(page, "コードの抜粋")).not.toBeChecked();
  expect(await copyReport(page)).toBe(sampleReport);
});

test("テストの有無を外すと、確認する場所のテストの有無と、テストがない場所の文を除く", async ({ page }) => {
  await openReport(page, sampleChanges);
  await switchOf(page, "テストの有無").click();

  // 変えると、読み直さずに下書きが変わる
  await expect(draft(page)).not.toContainText("テストあり");
  const expected = sampleReport.replaceAll(/ · テスト(?:あり|なし)$/gmu, "").replace(untested, "\n");
  expect(expected).not.toContain("テストなし");
  expect(await copyReport(page)).toBe(expected);
  expect(hashParams(page).get("tested")).toBe("hide");

  await switchOf(page, "テストの有無").click();
  await expect(draft(page)).toContainText("テストあり");
  expect(await copyReport(page)).toBe(sampleReport);
  expect(hashParams(page).has("tested")).toBe(false);
});

test("届く入口を外すと、届く入口の節と、確認する場所の入口を除く", async ({ page }) => {
  await openReport(page, sampleChanges);
  await switchOf(page, "届く入口").click();

  await expect(draft(page).locator("h3")).not.toContainText(["届く入口 2 件"]);
  const expected = sampleReport.replace(entries, "").replaceAll(/ · 入口 `[^`]+`/gu, "");
  expect(expected).not.toContain("POST /orders");
  expect(await copyReport(page)).toBe(expected);
  expect(hashParams(page).get("entries")).toBe("hide");
});

test("コードの抜粋を入れると、変更した関数のあるファイルの差分を、変更した関数の後に入れる", async ({ page }) => {
  const asked = await openWithDiff(page, sampleChanges, (file) => sampleDiffs[file] ?? notFound);
  await switchOf(page, "コードの抜粋").click();

  await expect(draft(page).locator("pre").first()).toContainText("func applyDiscount(sum, n int) int {");
  const expected = sampleReport.replace("### 届く入口", `${priceExcerpt}### 届く入口`);
  expect(await copyReport(page)).toBe(expected);
  // テストのファイルの関数だけが変わったファイルは、抜粋しない
  expect(asked).not.toContain("diff internal/order/price_test.go");
  expect(hashParams(page).get("excerpt")).toBe("show");

  // 開き直しても、選んだものが残る
  await page.reload();
  await expect(switchOf(page, "コードの抜粋")).toBeChecked();
  expect(await copyReport(page)).toBe(expected);
});

test("URL で選んだもの（テストの有無と届く入口を外し、抜粋を入れる）で開くと、その文を写す", async ({ page }) => {
  await openReport(page, sampleChanges);
  await page.goto(`${reportHash}&tested=hide&entries=hide&excerpt=show`);
  await expect(switchOf(page, "テストの有無")).not.toBeChecked();
  await expect(switchOf(page, "届く入口")).not.toBeChecked();
  await expect(switchOf(page, "コードの抜粋")).toBeChecked();

  const copied = await copyReport(page);
  expect(copied).toContain(priceExcerpt);
  expect(copied).not.toContain("テストあり");
  expect(copied).not.toContain("POST /orders");
});

test("コードに ``` や記号があっても、コードの塊が切れず、長い行と多い行は省いたと書く", async ({ page }) => {
  const odd = fileDiff([
    diffLine("+const fence = `"),
    diffLine("+```"),
    diffLine("-<script>alert(1)</script> | *a* _b_"),
    diffLine(`+${"x".repeat(longLine)}`),
    diffLine("+cut", { cut: 10 }),
    diffLine("+last", { noNewline: true }),
    ...Array.from({ length: manyLines }, (_, i) => diffLine(` line${i}`)),
  ]);
  await openWithDiff(page, sampleChanges, () => odd);
  await switchOf(page, "コードの抜粋").click();

  const copied = await copyReport(page);
  const block = [
    "````diff",
    "@@ -1,41 +1,45 @@",
    "+const fence = `",
    "+```",
    "-<script>alert(1)</script> | *a* _b_",
    `+${"x".repeat(lineWidth)} …`,
    "+cut …",
    "+last",
    String.raw`\ No newline at end of file`,
    ...Array.from({ length: shownSame }, (_, i) => ` line${i}`),
    "````",
    "",
    "残りの 18 行は省きました。",
  ].join("\n");
  expect(copied).toContain(`\`internal/order/price.go\`\n\n${block}\n\n### 届く入口`);
  await expect(draft(page).locator("pre").first()).toContainText("<script>alert(1)</script>");
});

test("変更した関数のあるファイルが多ければ、上から 3 つだけ読み、ほかは数を書く", async ({ page }) => {
  const files = Array.from({ length: manyFiles }, (_, i) => `pkg/f${i}.go`);
  const many: ChangesResponse = {
    ...sampleChanges,
    functions: files.map((file, id) => ({ file, functions: [{ id, name: `F${id}`, status: "modified", line: 1 }] })),
    counts: { ...sampleChanges.counts, changed: manyFiles },
  };
  const asked = await openWithDiff(page, many, () => fileDiff([diffLine("-a"), diffLine("+b")]));
  await switchOf(page, "コードの抜粋").click();

  const copied = await copyReport(page);
  expect(copied).toContain(
    "`pkg/f2.go`\n\n```diff\n@@ -1,1 +1,1 @@\n-a\n+b\n```\n\nほかの 1 ファイルは省きました。\n\n",
  );
  expect(copied).not.toContain("pkg/f3.go`\n\n```");
  expect(asked.filter((line) => line.startsWith("diff pkg/")).toSorted()).toStrictEqual([
    "diff pkg/f0.go",
    "diff pkg/f1.go",
    "diff pkg/f2.go",
  ]);
});

test("抜粋を読み込むまでと、読み込めなかったときは、抜粋のない文を写さない", async ({ page }) => {
  let release: (() => void) | undefined;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await openWithDiff(page, sampleChanges, async () => {
    await held;
    return serverError;
  });
  await switchOf(page, "コードの抜粋").click();

  const copy = page.getByRole("button", { name: "写す", exact: true });
  await expect(draft(page)).toContainText("コードの抜粋を読み込んでいます。");
  await expect(copy).toBeDisabled();

  release?.();
  await expect(draft(page)).toContainText("コードの抜粋を読み込めませんでした。抜粋を外せば、ほかを写せます。");
  await expect(copy).toBeDisabled();

  await switchOf(page, "コードの抜粋").click();
  expect(await copyReport(page)).toBe(sampleReport);
});

test("差分の答えが 404 のときも、読み込めなかったことにして、抜粋のない文を写さない", async ({ page }) => {
  await openWithDiff(page, sampleChanges, () => notFound);
  await switchOf(page, "コードの抜粋").click();

  await expect(draft(page)).toContainText("コードの抜粋を読み込めませんでした。抜粋を外せば、ほかを写せます。");
  await expect(page.getByRole("button", { name: "写す", exact: true })).toBeDisabled();
});

test("長い行は文字の単位で切り、切り目の絵文字を化けさせない", async ({ page }) => {
  const head = "a".repeat(lineWidth - 1);
  await openWithDiff(page, sampleChanges, () => fileDiff([diffLine(`+${head}😀bbb`)]));
  await switchOf(page, "コードの抜粋").click();

  expect(await copyReport(page)).toContain(`\n+${head}😀 …\n`);
});
