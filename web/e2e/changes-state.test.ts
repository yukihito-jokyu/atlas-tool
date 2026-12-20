// 「変更の確認」を開いてから結果が出るまで
import { expect, test } from "@playwright/test";
import type { Route } from "@playwright/test";

import type { ChangesResponse } from "../src/api-types";
import {
  answerChanges,
  branchButton,
  changeCounts,
  changeRows,
  changesHash,
  changesIn,
  changesOf,
  madePlace,
  openChanges,
  sampleChanges,
  sampleRows,
} from "./changes-server";
import { chooseDepth } from "./function-map-helpers";

const serverError = 500;
const missing = 404;
// 聞き直すなら、この間に必ず 1 回は聞く
const longerThanPoll = 2500;

const allDepths = changesOf([madePlace("A"), madePlace("B")], { depth: 0 });
const oneDepth = changesOf([madePlace("A")], { depth: 1 });

const analyzingText = "変える前と後のコードを解析しています";

test("解析していなければ 1 回だけ頼み、終わるまで聞き直して、結果を出す", async ({ page }) => {
  const state = { answer: changesIn("notAnalyzed") };
  const asked = await answerChanges(page, () => state.answer);
  await page.goto(changesHash);

  await expect(page.getByRole("status").filter({ hasText: analyzingText })).toBeVisible();
  await expect(branchButton(page)).toHaveText("feature/bulk-discount → main");
  await expect(changeCounts(page)).toHaveCount(0);
  state.answer = changesIn("analyzing");
  const before = asked.length;
  await expect.poll(() => asked.length).toBeGreaterThan(before + 1);
  state.answer = sampleChanges;

  await expect(changeRows(page)).toHaveCount(sampleRows);
  await expect(page.getByText(analyzingText)).toHaveCount(0);
  expect(asked.filter((item) => item === "POST")).toHaveLength(1);
  // 結果が出たら、聞き直さない
  const after = asked.length;
  await page.waitForTimeout(longerThanPoll);
  expect(asked).toHaveLength(after);
});

// 別のブランチを見るタブどうしが、互いの解析をやめ合わないようにする
test("頼んだ後に未解析に戻っても、自分からは頼み直さず、ボタンで頼み直せる", async ({ page }) => {
  const state = { answer: changesIn("notAnalyzed") };
  const asked = await answerChanges(page, () => state.answer);
  await page.goto(changesHash);

  await expect(page.getByRole("heading", { name: "解析が途中で止まりました", level: 2 })).toBeVisible();
  await page.waitForTimeout(longerThanPoll);
  expect(asked.filter((item) => item === "POST")).toHaveLength(1);

  await page.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect(page.getByText(analyzingText)).toBeVisible();
  expect(asked.filter((item) => item === "POST")).toStrictEqual(["POST", "POST"]);
  state.answer = sampleChanges;
  await expect(changeRows(page)).toHaveCount(sampleRows);
});

test("ほかのタブが頼んだ解析が止められても、自分からは頼み直さない", async ({ page }) => {
  const state = { answer: changesIn("analyzing") };
  const asked = await answerChanges(page, () => state.answer);
  await page.goto(changesHash);
  await expect(page.getByRole("status").filter({ hasText: analyzingText })).toBeVisible();
  state.answer = changesIn("notAnalyzed");

  await expect(page.getByRole("heading", { name: "解析が途中で止まりました", level: 2 })).toBeVisible();
  expect(asked).not.toContain("POST");
});

for (const { name, status } of [
  { name: "頼んだ解析の結果がなくなっていれば、頼み直す", status: 202 },
  { name: "頼むのに失敗していても、読み直して頼む", status: serverError },
]) {
  test(`ほかのブランチを見て戻ったとき、${name}`, async ({ page }) => {
    const asked = await answerChanges(page, (_, { branch }) =>
      branch === "main" ? changesIn("analyzed", { branch: "main" }) : changesIn("notAnalyzed"),
    );
    await page.route("/api/projects/*/changes", (route) => route.fulfill({ status, json: changesIn("analyzing") }), {
      times: 1,
    });
    await page.goto(changesHash);
    const stopped = status === serverError ? "変更を読み込めませんでした" : "解析が途中で止まりました";
    await expect(page.getByRole("heading", { name: stopped, level: 2 })).toBeVisible();

    await branchButton(page).click();
    await page.getByRole("menuitem", { name: /^main/u }).click();
    await expect(page.getByRole("heading", { name: /どちらも main です/u })).toBeVisible();
    await page.goBack();

    await expect.poll(() => asked.filter((item) => item === "POST")).toHaveLength(1);
  });
}

test("ほかのブランチを見て戻っただけでは、失敗した解析を頼み直さない", async ({ page }) => {
  const asked = await answerChanges(page, (_, { branch }) =>
    branch === "main" ? changesIn("analyzed", { branch: "main" }) : changesIn("failed", { problem: "other" }),
  );
  await page.goto(changesHash);
  const failed = page.getByRole("heading", { name: "ブランチの変更を解析できませんでした", level: 2 });
  await page.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect.poll(() => asked.filter((item) => item === "POST")).toHaveLength(1);
  await expect(failed).toBeVisible();

  await branchButton(page).click();
  await page.getByRole("menuitem", { name: /^main/u }).click();
  await expect(page.getByRole("heading", { name: /どちらも main です/u })).toBeVisible();
  await page.goBack();

  await expect(failed).toBeVisible();
  expect(asked.filter((item) => item === "POST")).toHaveLength(1);
});

test("頼んだものが届く前に深さを変えても、届くのを待って読み、止まったとは出さない", async ({ page }) => {
  const asked = await answerChanges(page, () => (asked.includes("POST") ? sampleChanges : changesIn("notAnalyzed")));
  const held: Route[] = [];
  await page.route(
    "/api/projects/*/changes",
    (route) => {
      held.push(route);
    },
    { times: 1 },
  );
  await page.goto(changesHash);
  await expect.poll(() => held.length).toBe(1);

  await page.goto(`${changesHash}&depth=all`);
  await page.waitForTimeout(longerThanPoll);
  expect(asked).toStrictEqual(["GET 3"]);
  await held[0]?.fallback();

  await expect(changeRows(page)).toHaveCount(sampleRows);
  expect(asked).toStrictEqual(["GET 3", "POST", "GET all"]);
});

test("画面を離れたら、聞き直すのをやめる", async ({ page }) => {
  const asked = await answerChanges(page, () => changesIn("analyzing"));
  await page.goto(changesHash);
  await expect(page.getByText(analyzingText)).toBeVisible();

  await page.getByRole("navigation", { name: "機能" }).getByRole("link", { name: "つながり" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();

  const left = asked.length;
  await page.waitForTimeout(longerThanPoll);
  expect(asked).toHaveLength(left);
});

const failures = [
  { problem: "detached", title: "ブランチにいないので、比べられません" },
  { problem: "noBase", title: "比べる先のブランチが見つかりません" },
  { problem: "nothingReadable", title: "変更の後のコードに、読めるパッケージがありません" },
  { problem: "outsideGit", title: "git で管理していないフォルダなので、変更を確かめられません" },
  { problem: "other", title: "ブランチの変更を解析できませんでした" },
  // Object から受け継いだ名前を、理由として使わない
  { problem: "constructor", title: "ブランチの変更を解析できませんでした" },
];

for (const { problem, title } of failures) {
  test(`失敗の理由 ${problem} を文で出し、数は出さない`, async ({ page }) => {
    const asked = await openChanges(page, changesIn("failed", { problem, branch: "", base: "" }));

    await expect(page.getByRole("alert")).toContainText(title);
    await expect(changeCounts(page)).toHaveCount(0);
    expect(asked).toStrictEqual(["GET 3"]);
  });
}

test("失敗した後は、ボタンで解析を頼み直せる", async ({ page }) => {
  const state = { answer: changesIn("failed", { problem: "other" }) };
  const asked = await answerChanges(page, () => state.answer);
  await page.goto(changesHash);

  await page.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect(page.getByText(analyzingText)).toBeVisible();
  state.answer = sampleChanges;

  await expect(changeRows(page)).toHaveCount(sampleRows);
  expect(asked.filter((item) => item === "POST")).toHaveLength(1);
});

test("読み込めなければ、解析を頼まずに、もう一度読み込める", async ({ page }) => {
  const state: { answer: ChangesResponse | number } = { answer: serverError };
  const asked = await answerChanges(page, () => state.answer);
  await page.goto(changesHash);
  await expect(page.getByRole("alert")).toContainText("変更を読み込めませんでした");

  state.answer = sampleChanges;
  await page.getByRole("button", { name: "もう一度読み込む" }).click();

  await expect(changeRows(page)).toHaveCount(sampleRows);
  expect(asked).not.toContain("POST");
});

test("開いている間に一覧から外したプロジェクトは、ないことを文で出す", async ({ page }) => {
  await answerChanges(page, () => missing);
  await page.goto(changesHash);

  await expect(page.getByRole("heading", { name: "プロジェクトが見つかりません", level: 2 })).toBeVisible();
});

test("NAV-03。深さは URL に入り、戻る、開き直しで同じ結果が出る", async ({ page }) => {
  const asked = await answerChanges(page, (depth) => (depth === "all" ? allDepths : sampleChanges));
  await page.goto(changesHash);

  await chooseDepth(page, "すべて");
  await expect(changeRows(page)).toHaveCount(allDepths.counts.impacts);
  await expect(changeCounts(page)).not.toContainText("段まで");
  expect(new URL(page.url()).hash).toBe("#/diff?project=shop-api&depth=all");

  await page.reload();
  await expect(changeRows(page)).toHaveCount(allDepths.counts.impacts);
  await page.goBack();
  await expect(changeRows(page)).toHaveCount(sampleRows);
  expect(asked).not.toContain("POST");
});

test("深さを続けて変えて、前の答えが後から届いても、選んでいる深さの結果を出す", async ({ page }) => {
  await answerChanges(page, (depth) => (depth === "1" ? oneDepth : sampleChanges));
  const held: Route[] = [];
  await page.route(/changes\?depth=all$/u, (route) => {
    held.push(route);
  });
  await page.goto(changesHash);
  await expect(changeRows(page)).toHaveCount(sampleRows);

  await chooseDepth(page, "すべて");
  // 答えを待つ間は、前の結果を、前の深さの名前のまま出す
  await expect(changeCounts(page)).toContainText("影響する関数53 段まで");
  await chooseDepth(page, "1 段だけ");
  await expect(changeRows(page)).toHaveCount(1);

  const late = page.waitForResponse(/depth=all/u);
  await held[0]?.fulfill({ json: allDepths });
  await (await late).finished();
  await page.evaluate(async () => {
    await new Promise((resolve) => {
      requestAnimationFrame(resolve);
    });
  });
  await expect(changeRows(page)).toHaveCount(1);
});

test("プロジェクトを切り替えると、前のプロジェクトの結果を残さない", async ({ page }) => {
  await openChanges(page);
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await page.route("/api/projects/market-api/changes*", (route) => route.fulfill({ json: changesIn("analyzing") }));

  await page.goto("/#/diff?project=market-api");

  await expect(page.getByText(analyzingText)).toBeVisible();
  await expect(changeRows(page)).toHaveCount(0);
});

test("プロジェクトを選んでいなければ、選び方を出す", async ({ page }) => {
  await page.goto("/#/diff");

  await expect(page.getByRole("heading", { name: "変更の確認", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "プロジェクトを選んでいません", level: 2 })).toBeVisible();
});
