// NFR-04 の確かめ方（#116）が、応答とコードにない文を見つけ、応答の文を認めることを確かめる
import { expect, test } from "@playwright/test";

import { answerEntry, sampleEntry } from "./entry-server";
import { arrivals } from "./navigation-routes";
import { answerWorld } from "./navigation-world";
import { recordAnswers } from "./screen-texts";

const comment = "注文をまとめて倉庫へ送る。";
const made = "この関数は注文の合計を計算して返します。";

test("関数のコメントは応答の文として認め、どこにもない文は見つける", async ({ page }) => {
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

  expect(await unexplained()).toStrictEqual([]);

  await page.evaluate((text) => {
    const added = document.createElement("p");
    added.textContent = text;
    document.querySelector("main")?.append(added);
  }, made);

  expect(await unexplained()).toStrictEqual([`この関数は注文の合計を計算して返します（${made}）`]);
});
