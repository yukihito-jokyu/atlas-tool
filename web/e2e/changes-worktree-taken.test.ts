// DIF-02。作業中の変更の結果を、編集した後も、調べたときの中身のままにする
import { expect, test } from "@playwright/test";

import {
  answerChanges,
  changeRows,
  changesIn,
  changesOf,
  commitLength,
  madePlace,
  worktreeChanges,
  worktreeHash,
} from "./changes-server";
import { answerFiles, diffRows, fileRows, priceTest } from "./diff-server";
import { chooseDepth } from "./function-map-helpers";

const edited = worktreeChanges(changesOf([madePlace("OfWorktree")]));

test("編集した後に深さを変えても、戻っても、調べたときの中身の結果のままにする", async ({ page }) => {
  const all = { ...edited, places: [madePlace("OfWorktree"), madePlace("Far")], depth: 0 };
  const state = { isEdited: false };
  const asked = await answerChanges(page, (depth, { head }) => {
    if (state.isEdited && head === "") {
      return worktreeChanges(changesIn("notAnalyzed", { headCommit: "c".repeat(commitLength) }));
    }
    // 結果を出した後に、ブランチも切り替えた
    return { ...(depth === "all" ? all : edited), branch: state.isEdited ? "main" : edited.branch };
  });
  const askedFiles = await answerFiles(page);
  await page.goto(worktreeHash);
  await expect(changeRows(page)).toHaveCount(1);
  await expect(diffRows(page)).not.toHaveCount(0);
  const read = askedFiles.length;

  state.isEdited = true;
  await chooseDepth(page, "すべて");
  await expect(changeRows(page)).toHaveCount(all.places.length);
  await expect(page.locator(".changes-commits")).toHaveText("feature/bulk-discount の最後のコミットと比べた結果です");
  await page.goBack();
  await expect(changeRows(page)).toHaveCount(1);

  await fileRows(page).filter({ hasText: "price_test.go" }).click();
  await expect.poll(() => askedFiles.slice(read)).toStrictEqual([`diff ${priceTest} 作業中`]);
  expect(asked).toStrictEqual(["GET 3 作業中", "GET all 作業中 b a", "GET 3 作業中 b a"]);

  // 調べ直すときは、今の中身で比べる
  const again = ["GET 3 作業中", "POST 作業中"];
  asked.length = 0;
  await page.getByRole("button", { name: "調べ直す" }).click();
  await expect.poll(() => asked.slice(0, again.length)).toStrictEqual(again);
});

test("深さを変えたときに、比べた結果がもうなければ、今の中身に替えず、調べ直させる", async ({ page }) => {
  const asked = await answerChanges(page, (_, { head }) =>
    head === ""
      ? edited
      : worktreeChanges(changesIn("failed", { problem: "worktreeMoved", baseCommit: "", headCommit: "" })),
  );
  await page.goto(worktreeHash);
  const again = page.getByRole("button", { name: "調べ直す" });
  await expect(changeRows(page)).toHaveCount(1);
  await again.click();
  await expect.poll(() => asked).toStrictEqual(["GET 3 作業中", "GET 3 作業中"]);
  await expect(changeRows(page)).toHaveCount(1);
  asked.length = 0;

  await chooseDepth(page, "すべて");
  const alert = page.getByRole("alert");
  await expect(alert).toContainText("比べたときの中身が、もう残っていません");
  await expect(alert).toContainText("「調べ直す」を押すと、今の中身で比べます");
  await page.goBack();
  await expect.poll(() => asked).toStrictEqual(["GET all 作業中 b a", "GET 3 作業中 b a"]);
  await expect(alert).toBeVisible();

  asked.length = 0;
  await again.click();
  await expect(changeRows(page)).toHaveCount(1);
  expect(asked).toStrictEqual(["GET 3 作業中"]);
});
