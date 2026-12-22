// DIF-15。「変更の確認」で、変更がないときと、コンパイルできないときの理由
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import {
  brokenIn,
  changeCounts,
  changePlaces,
  changeRows,
  changesIn,
  openChanges,
  sampleChanges,
  sampleRows,
} from "./changes-server";
import { textProblemsIn } from "./overlaps";

const noFiles = { files: 0, goFiles: 0 };
const addedTest = [{ file: "a_test.go", functions: [{ id: 0, name: "TestA", status: "added", test: true, line: 3 }] }];

const unchanged = [
  {
    name: "確かめるブランチが比べる先と同じとき",
    more: { branch: "main", commits: 0, last: "", ...noFiles },
    title: "確かめるブランチと比べる先が、どちらも main です",
    description: "変更を確かめるブランチを選んでください",
  },
  {
    name: "比べる先にないコミットがないとき",
    more: { commits: 0, last: "", ...noFiles },
    title: "main にないコミットはありません",
    description: "もう main に取り込まれたか、main から分かれた後に、まだコミットしていません",
  },
  {
    name: "コミットがあっても中身が同じとき",
    more: noFiles,
    title: "ファイルの中身は変わっていません",
    description: "コミットは 3 件ありますが",
  },
  {
    name: "Go のファイルを変えていないとき",
    more: { files: 2, goFiles: 0 },
    title: "Go のファイルは変わっていません",
    description: "ほかのファイルが 2 件変わっています",
  },
  {
    name: "テストだけを変えたとき",
    more: { functions: addedTest },
    title: "テストのほかに、変更した関数はありません",
    description: "テストの関数は、数にも影響にも入れません",
  },
  {
    name: "関数を変えていないとき",
    more: {},
    title: "変更した関数は 0 件です",
    description: "型、変数、コメントだけの変更は数えません",
  },
  {
    name: "読めないファイルがあって、関数を変えたかがわからないとき",
    more: { unread: ["a.go"], functions: addedTest },
    title: "変更した関数は見つかりませんでした",
    description: "解析に入っていない Go のファイルが変わっているので、ないとは言い切れません",
  },
];

function notices(page: Page) {
  return page.getByRole("list", { name: "結果に入っていないもの" }).getByRole("listitem");
}

for (const { name, more, title, description } of unchanged) {
  test(`${name}は、何が変わっていないのかを出す`, async ({ page }) => {
    const asked = await openChanges(page, changesIn("analyzed", { ...more, uncommitted: true }));

    await expect(page.getByRole("heading", { name: title, level: 2 })).toBeVisible();
    await expect(page.locator(".changes-body")).toContainText(description);
    await expect(notices(page).first()).toContainText("まだコミットしていない変更");
    await expect(changePlaces(page)).toHaveCount(0);
    // テストの関数を変えていなければ、流すテストの欄は出さない
    await expect(page.getByRole("region", { name: "流すテスト" })).toHaveCount("functions" in more ? 1 : 0);
    expect(asked).toStrictEqual(["GET 3"]);
  });
}

test("読めなかったパッケージを、変える前、変えた後、両方に分けて、理由と場所を出す", async ({ page }) => {
  await openChanges(page, {
    ...sampleChanges,
    unreadable: [
      brokenIn("before"),
      brokenIn("before", { package: "m/old", reason: "list", file: "", line: 0 }),
      brokenIn("after", { line: 20 }),
      brokenIn("after", { package: "m/a", reason: "type", cause: "m/b" }),
      brokenIn("after", { package: "m/b", reason: "type", test: true }),
    ],
  });

  await expect(notices(page)).toHaveText([
    "変える前と後のどちらのコードでも、読めなかったパッケージが 1 件あり、影響を見落としているかもしれません。誤りを直してコミットすると、結果に入ります。 shop-api/internal/broken（構文の誤り、internal/broken/a.go:20）",
    "変えた後のコードで、読めなかったパッケージが 2 件あり、影響を見落としているかもしれません。誤りを直してコミットすると、結果に入ります。 m/a（m/b を読めないため） m/b（テストの型の誤り、internal/broken/a.go:12）",
    "変える前のコードで、読めなかったパッケージが 1 件あり、消した関数とその影響を見落としているかもしれません。 m/old（go がパッケージとして扱えない）",
  ]);
  await expect(changeRows(page)).toHaveCount(sampleRows);
});

test("変えた後のコードをすべて読めなければ、どのパッケージをなぜ読めないかと、直し方を出す", async ({ page }) => {
  const names = ["m/a", "m/b", "m/c", "m/d"];
  await openChanges(
    page,
    changesIn("failed", {
      problem: "nothingReadable",
      unreadable: names.map((name) => brokenIn("after", { package: name })),
    }),
  );

  const alert = page.getByRole("alert");
  await expect(alert).toContainText("変更の後のコードに、読めるパッケージがありません");
  await expect(alert).toContainText("4 件のパッケージを読めませんでした");
  await expect(alert).toContainText("m/a（構文の誤り、internal/broken/a.go:12） m/b（");
  await expect(alert).toContainText("ほか 1 件");
  await expect(alert).not.toContainText("m/d");
  await expect(alert).toContainText("go build ./...");
  await expect(changeCounts(page)).toHaveCount(0);
});

test("変えた後のコードに Go のファイルがなければ、誤りがあるとは出さない", async ({ page }) => {
  await openChanges(page, changesIn("failed", { problem: "nothingReadable" }));

  const alert = page.getByRole("alert");
  await expect(alert).toContainText("変更の後のコードに、解析する Go のファイルがありません");
  await expect(alert).toContainText("//go:build などのビルドの条件で外れています");
  await expect(alert).not.toContainText("go build");
});

const widths = { 広い: 1440, 差分の下に置く: 1024, スマートフォンの: 390 };
const long = "shop-api/internal/adapter/handlers/payment_confirmation_from_the_external_provider";

for (const [name, width] of Object.entries(widths)) {
  for (const state of ["failed", "analyzed"]) {
    test(`${name}幅で、${state} の長い理由の文字が重ならず、はみ出さない`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      const unreadable = ["a", "b", "c"].map((last) =>
        brokenIn("after", { package: `${long}/${last}`, file: `${long}/${last}/handler.go` }),
      );
      const branch = "feature/confirm-payments-from-the-external-provider-of-the-old-and-the-new-payment-service";
      await openChanges(
        page,
        changesIn(state, {
          problem: state === "failed" ? "nothingReadable" : "",
          unreadable,
          branch,
          ...noFiles,
          commits: 0,
        }),
      );
      await expect(page.locator(".changes-body .state-view")).toBeVisible();

      const { compared, problems } = await textProblemsIn(page, ".changes");
      expect(compared).toBeGreaterThan(0);
      expect(problems).toStrictEqual([]);
    });
  }
}
