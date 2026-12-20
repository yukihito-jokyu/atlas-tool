// DIF-04。差分に出すものと、並び
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ChangedFileItem, FileDiffResponse } from "../src/api-types";
import {
  answerChanges,
  changesHash,
  changesIn,
  changesOf,
  madePlace,
  openChanges,
  sampleChanges,
} from "./changes-server";
import { answerFiles, changedFile, diffLine, diffPane, diffRows, fileDiff, fileRows } from "./diff-server";
import { textProblemsIn } from "./overlaps";

const leastTexts = 30;
const longDiff = 2;
const asksOfFirst = 2;
const loadingHeight = 320;
const layouts = [
  { colorScheme: "light", width: 1440, split: true },
  { colorScheme: "dark", width: 1440, split: true },
  { colorScheme: "light", width: 1280, split: true },
  { colorScheme: "light", width: 1024, split: false },
  { colorScheme: "light", width: 768, split: false },
  { colorScheme: "light", width: 390, split: false },
] as const;

async function openDiff(page: Page, file: ChangedFileItem, diff: FileDiffResponse) {
  await answerChanges(page, () => changesIn("analyzed"));
  await answerFiles(
    page,
    () => [file],
    () => diff,
  );
  await page.goto(changesHash);
  await expect(fileRows(page)).toHaveCount(1);
}

const onlyNotes: Array<{
  name: string;
  file: ChangedFileItem;
  diff?: Partial<FileDiffResponse>;
  row: string;
  note: string;
}> = [
  {
    name: "文字でないファイル",
    file: changedFile("logo.png", { binary: true, added: 0 }),
    row: "logo.png文字でない",
    note: "文字のファイルではないので、差分を出せません。",
  },
  {
    name: "名前だけの変更",
    file: changedFile("docs/new.md", { status: "renamed", oldPath: "old.md", added: 0 }),
    row: "docs/new.md名前の変更+0−0",
    note: "old.md から名前を変えました。中身は変えていません。",
  },
  {
    name: "実行できるかだけの変更",
    file: changedFile("run.sh", { added: 0 }),
    diff: { after: "executable" },
    row: "run.sh+0−0",
    note: "実行できるようにしました。中身は変えていません。",
  },
  {
    name: "空のファイルの追加",
    file: changedFile("empty.txt", { status: "added", added: 0 }),
    diff: { before: "" },
    row: "empty.txt追加+0−0",
    note: "空のファイルです。",
  },
  {
    name: "空のファイルの削除",
    file: changedFile("empty.txt", { status: "deleted", added: 0 }),
    diff: { after: "" },
    row: "empty.txt削除+0−0",
    note: "空のファイルです。",
  },
];

for (const { name, file, diff, row, note } of onlyNotes) {
  test(`${name}では、行の代わりに理由を出す`, async ({ page }) => {
    await openDiff(page, file, fileDiff([], diff));

    await expect(fileRows(page)).toHaveText(row);
    await expect(diffPane(page).getByRole("list", { name: "差分について" })).toHaveText(note);
    await expect(diffRows(page).locator(".code-number")).toHaveCount(0);
  });
}

const withNotes: typeof onlyNotes = [
  {
    name: "リンクにしたファイル",
    file: changedFile("a.go", { status: "type", deleted: 1 }),
    diff: { after: "symlink" },
    row: "a.go種類の変更+1−1",
    note: "ファイルをシンボリックリンクに変えました。前の中身をすべて消し、後の中身をすべて足したものとして出しています。リンクの中身は、指す先の名前です。",
  },
  {
    name: "サブモジュール",
    file: changedFile("lib", { submodule: true, deleted: 1 }),
    diff: { before: "submodule", after: "submodule" },
    row: "libサブモジュール+1−1",
    note: "サブモジュールの中身は、指すコミットです。",
  },
  {
    name: "UTF-8 でないファイル",
    file: changedFile("sjis.txt", { deleted: 1 }),
    diff: { replaced: true },
    row: "sjis.txt+1−1",
    note: "UTF-8 でない文字を「�」に置き換えています。同じに見える行でも、中身が違うことがあります。",
  },
  {
    name: "途中までの差分",
    file: changedFile("big.txt", { deleted: 1 }),
    diff: { omitted: 1234 },
    row: "big.txt+1−1",
    note: "差分が大きいので、初めの 2 行だけを出しています。残りの 1,234 行は出していません。",
  },
];

for (const { name, file, diff, row, note } of withNotes) {
  test(`${name}では、行の上に、何を出しているかを書く`, async ({ page }) => {
    await openDiff(page, file, fileDiff([diffLine("-before"), diffLine("+after")], diff));

    await expect(fileRows(page)).toHaveText(row);
    await expect(diffPane(page).getByRole("list", { name: "差分について" })).toHaveText(note);
    await expect(diffRows(page).filter({ hasText: "before" })).toHaveCount(1);
  });
}

test("改行だけの変更、終わりの改行、長い行、離れた所の間がわかる", async ({ page }) => {
  const far = { old: 40, new: 41, lines: [diffLine(" far")] };
  await openDiff(page, changedFile("a.txt", { added: 2, deleted: 2 }), {
    ...fileDiff([]),
    hunks: [
      {
        old: 1,
        new: 1,
        lines: [
          diffLine("-same", { cr: true }),
          diffLine("+same"),
          diffLine("-end", { noNewline: true }),
          diffLine("+end", { cut: 12_345 }),
          diffLine("+more"),
        ],
      },
      far,
    ],
  });

  await expect(diffRows(page)).toHaveText([
    "1−消した行、変える前の 1 行目 same改行は CRLF",
    "1+足した行、1 行目 same",
    "2−消した行、変える前の 2 行目 end終わりに改行なし",
    "2+足した行、2 行目 end… 残り 12,345 バイト",
    "3+足した行、3 行目 more",
    "変わっていない 37 行",
    "4141 行目 far",
  ]);
});

// 改行が CRLF のままのファイルで、すべての行に印を付けない
test("どの行も CRLF なら、改行の印を付けない", async ({ page }) => {
  await openDiff(
    page,
    changedFile("a.txt", { deleted: 1 }),
    fileDiff([diffLine(" a", { cr: true }), diffLine("-b", { cr: true }), diffLine("+c", { cr: true })]),
  );

  await expect(diffRows(page)).toHaveText([/a$/u, /b$/u, /c$/u]);
});

test("変更した関数を、足したか、消したか、移したかを付けて出し、数に入れないテストを分ける", async ({ page }) => {
  await openChanges(page, {
    ...sampleChanges,
    functions: [
      {
        file: "internal/order/price.go",
        functions: [
          { id: 0, name: "T.New", oldName: "T.Old", status: "renamed", line: 1, oldLine: 1 },
          { id: 1, name: "Gone", status: "deleted", oldLine: 2 },
          { id: 2, name: "Added", status: "added", line: 3 },
          { id: 3, name: "Out", status: "modified", oldLine: 4, otherFile: "b.go" },
          { id: 4, name: "In", status: "modified", line: 5, otherFile: "c.go" },
          { id: 5, name: "TestA", status: "modified", line: 6, oldLine: 6, test: true },
        ],
      },
    ],
  });

  // 消した行では、前の名前を太字にする
  await answerFiles(page, undefined, () =>
    fileDiff([diffLine("-func (t *T) Old() {"), diffLine("+func (t *T) New() {"), diffLine("+func New() {")]),
  );
  await page.reload();
  await expect(diffRows(page).locator("b")).toHaveText(["Old", "New"]);
  await expect(diffPane(page).locator(".diff-foot p")).toHaveText([
    "変更した関数 T.New（T.Old から変更）、Gone（削除）、Added（追加）、Out（b.go へ移した）、In（c.go から移した）",
    "変更したテスト TestA。数には入れていません",
  ]);
});

for (const { name, file, unread, text } of [
  {
    name: "Go でないファイル",
    file: "README.md",
    unread: [],
    text: "Go のファイルではないので、影響は調べていません。",
  },
  {
    name: "解析に入っていないファイル",
    file: "x.go",
    unread: ["x.go"],
    text: "解析に入っていないので、変更した関数はわかりません。",
  },
  {
    name: "UTF-8 でない名前の、解析に入っていないファイル",
    file: '"\\xff.go"',
    unread: ['"\\xff.go"'],
    text: "解析に入っていないので、変更した関数はわかりません。",
  },
]) {
  test(`DIF-13。${name}では、変更した関数の代わりに理由を出す`, async ({ page }) => {
    await answerChanges(page, () => changesIn("analyzed", { unread }));
    await answerFiles(
      page,
      () => [changedFile(file)],
      () => fileDiff([diffLine("+a")]),
    );
    await page.goto(changesHash);

    await expect(diffPane(page).locator(".diff-foot")).toHaveText(text);
  });
}

test("差分を読む間も、欄を縮めない", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  let release: (() => void) | undefined;
  const slow = new Promise<void>((resolve) => {
    release = resolve;
  });
  const asked = await answerFiles(page, undefined, async () => {
    await slow;
    return fileDiff([diffLine("+a")]);
  });
  await page.goto(changesHash);
  await expect.poll(() => asked.length).toBe(asksOfFirst);

  const box = await diffPane(page).locator(".state-loading").boundingBox();
  expect(box?.height).toBeGreaterThanOrEqual(loadingHeight);
  release?.();
  await expect(diffRows(page)).toHaveCount(1);
});

const longName = "PaymentConfirmationHandler.HandleConfirmationFromTheExternalProviderOfTheOldAndTheNewPaymentService";
const longFile =
  "../internal/adapter/web/handlers/projects/analysis/internal/adapter/web/handlers/payment_confirmation_of_the_external_provider.go";

for (const { colorScheme, width, split } of layouts) {
  test(`${colorScheme}、幅 ${width} で、長い名前でも、文字が重ならず、はみ出さない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width, height: 1000 });
    const more = { oldPath: longFile, status: "renamed", added: 200_000, deleted: 200_000 };
    await answerChanges(page, () => ({
      ...changesOf([madePlace("Use"), ...(sampleChanges.places ?? [])]),
      functions: [
        { file: longFile, functions: [{ id: 0, name: longName, oldName: longName, status: "renamed", line: 1 }] },
      ],
    }));
    await answerFiles(
      page,
      () => [changedFile(longFile, more), changedFile("logo.png", { binary: true, status: "added" })],
      () =>
        fileDiff([diffLine(`-func ${longName}()`, { noNewline: true }), diffLine("+a", { cut: 9 })], {
          replaced: true,
        }),
    );
    await page.goto(changesHash);
    await expect(diffRows(page)).toHaveCount(longDiff);

    const { compared, problems } = await textProblemsIn(page, ".changes");
    expect(compared).toBeGreaterThan(leastTexts);
    expect(problems).toStrictEqual([]);
    const [left, right] = await Promise.all([
      diffPane(page).boundingBox(),
      page.getByRole("list", { name: "変更の数" }).boundingBox(),
    ]);
    // 狭いときは縦に並べる
    expect((right?.x ?? 0) >= (left?.x ?? 0) + (left?.width ?? 0)).toBe(split);
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(wide).toBe(0);
  });
}
