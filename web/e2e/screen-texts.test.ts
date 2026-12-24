// NFR-04 の確かめ方（#116）が、応答とコードにない文を見つけ、応答の文を認めることを確かめる
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { answerEntry, sampleEntry } from "./entry-server";
import { arrivals } from "./navigation-routes";
import { answerWorld } from "./navigation-world";
import { recordAnswers } from "./screen-texts";

const made = "この関数は注文の合計を計算して返します。";
const madeInEnglish = "This function returns the total of the order.";

// 入口から見るを、呼ばれる順の行のコメントをすべて comment にして開く
async function openEntry(page: Page, comment: string) {
  await answerWorld(page);
  await answerEntry(page, (asked) => {
    const entry = sampleEntry(asked);
    for (const step of entry.steps ?? []) {
      step.comment = comment;
    }
    return entry;
  });
  const unexplained = await recordAnswers(page);
  await page.goto("/#/entry?project=shop-api");
  await arrivals.entry(page);
  await expect(page.getByText(comment).first()).toBeVisible();
  return unexplained;
}

async function addText(page: Page, text: string) {
  await page.evaluate((added) => {
    const p = document.createElement("p");
    p.textContent = added;
    document.querySelector("main")?.append(p);
  }, text);
}

for (const comment of ["注文をまとめて倉庫へ送る。", "Client sends payments to the bank."]) {
  test(`関数のコメント「${comment}」は応答の文として認め、どこにもない文は見つける`, async ({ page }) => {
    const unexplained = await openEntry(page, comment);

    expect(await unexplained()).toStrictEqual([]);

    await addText(page, made);

    expect(await unexplained()).toStrictEqual([`この関数は注文の合計を計算して返します（${made}）`]);
  });
}

test("英語の作り文は、部品のコードに同じ語があっても見つける", async ({ page }) => {
  const unexplained = await openEntry(page, "注文をまとめて倉庫へ送る。");
  await addText(page, madeInEnglish);

  const found = await unexplained();

  expect(found.length).toBeGreaterThan(0);
  expect(found.filter((word) => !word.endsWith(`（${madeInEnglish}）`))).toStrictEqual([]);
});

for (const attribute of ["title", "aria-label", "placeholder"]) {
  test(`見えている要素の ${attribute} に入れた作り文を見つける`, async ({ page }) => {
    const unexplained = await openEntry(page, "注文をまとめて倉庫へ送る。");
    await page
      .getByRole("treeitem")
      .first()
      .evaluate((row, name) => row.setAttribute(name, "この関数は注文を保存します。"), attribute);

    expect(await unexplained()).toStrictEqual(["この関数は注文を保存します（この関数は注文を保存します。）"]);
  });
}
