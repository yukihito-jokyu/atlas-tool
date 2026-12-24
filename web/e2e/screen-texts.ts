// NFR-04。画面に出ている文が、API の応答（関数のコメントと解析結果）と、画面のコードに書いた定型文だけでできているかを確かめる
import type { Page } from "@playwright/test";
import { parseSync, Visitor } from "vite";

// 句読点、記号、数字、空白で切った語ごとに比べる。名前と数を差し込んだ定型文も、語に分ければ定型文の一部になる
const separators = /[\s\p{P}\p{S}\p{N}]+/u;
// 「ファイルを読む」と「を進めています」のように、定型文の 2 つの部分が切れ目なく続く語がある。
// 1 文字ずつに分ければどの語も見つかるので、分けるのは 3 つまで、1 つを 2 文字以上にする
const maxPieces = 3;
const minPiece = 2;
// 英字の続き（英語の語）は、応答か画面のコードの文字列の中に、前後に英字が続かない形であることを確かめる。
// 部分で見つかればよいとすると、is が list の中に見つかるように、短い英語の作り文を見逃す
const latinWord = /[A-Za-z]+/gu;
// 人が読む文を入れる属性。aria-label は読み上げる
const textAttributes = ["title", "aria-label", "placeholder"];

type Answered = { answered: string[]; reading: Array<Promise<void>> };

// 画面が fetch で受け取った JSON の文字列を、ページの中に覚える。画面より先に動かす
function keepAnswers() {
  const store: Answered = { answered: [], reading: [] };
  Object.assign(globalThis, { atlasAnswered: store });
  function stringsIn(value: unknown) {
    if (typeof value === "string") {
      store.answered.push(value);
    } else if (typeof value === "object" && value !== null) {
      for (const item of Object.values(value)) {
        stringsIn(item);
      }
    }
  }
  async function keep(response: Response) {
    try {
      stringsIn(await response.json());
    } catch {
      // 本文のない応答と、JSON でない応答には、文字列がない
    }
  }
  const original = globalThis.fetch;
  globalThis.fetch = async (...args) => {
    const response = await original(...args);
    store.reading.push(keep(response.clone()));
    return response;
  };
}

async function answeredOf(page: Page) {
  return await page.evaluate(async () => {
    const { atlasAnswered } = globalThis as unknown as { atlasAnswered: Answered };
    await Promise.all(atlasAnswered.reading);
    return atlasAnswered.answered;
  });
}

// 見えている文字と、見えている要素の textAttributes の文
async function shownTexts(page: Page) {
  return await page.evaluate((attributes) => {
    const shown: string[] = [];
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
      const text = node.textContent?.trim() ?? "";
      if (text !== "" && node.parentElement?.checkVisibility({ visibilityProperty: true }) === true) {
        shown.push(text);
      }
    }
    for (const element of document.body.querySelectorAll(attributes.map((name) => `[${name}]`).join(","))) {
      if (element.checkVisibility({ visibilityProperty: true })) {
        shown.push(...attributes.flatMap((name) => element.getAttribute(name)?.trim() || []));
      }
    }
    return shown;
  }, textAttributes);
}

type Fs = { readdirSync: (path: URL) => string[]; readFileSync: (path: URL, encoding: "utf8") => string };

// 画面のコード（web/src）に書いた文字列。読み込んだ JS の全文には部品（React など）のコードも入り、英語の語がたいてい見つかるので使わない
function sourceStrings() {
  // Node の型を入れていないので、使う関数の型をここに書く
  const fs = (
    globalThis as unknown as { process: { getBuiltinModule: (id: "node:fs") => Fs } }
  ).process.getBuiltinModule("node:fs");
  const src = new URL("../src/", import.meta.url);
  const strings: string[] = [];
  const visitor = new Visitor({
    Literal: (node) => {
      if (typeof node.value === "string") {
        strings.push(node.value);
      }
    },
    TemplateElement: (node) => {
      strings.push(node.value.cooked ?? node.value.raw);
    },
    JSXText: (node) => {
      strings.push(node.value);
    },
  });
  for (const name of fs.readdirSync(src).filter((file) => /\.tsx?$/u.test(file))) {
    visitor.visit(parseSync(name, fs.readFileSync(new URL(name, src), "utf8")).program);
  }
  return strings;
}

function isMadeOf(word: string, known: string, pieces: number): boolean {
  if (known.includes(word)) {
    return true;
  }
  if (pieces === 1) {
    return false;
  }
  for (let end = minPiece; end <= word.length - minPiece; end += 1) {
    if (known.includes(word.slice(0, end)) && isMadeOf(word.slice(end), known, pieces - 1)) {
      return true;
    }
  }
  return false;
}

// 開く前に呼ぶ。返す関数は、応答にも画面のコードにもない語を、その語を含む文とともに返す
export async function recordAnswers(page: Page) {
  await page.addInitScript(keepAnswers);
  const strings = sourceStrings();

  return async function unexplained() {
    // 文字を読んだ後に応答を読む。先に読むと、その間に届いた応答で描いた文字を、応答にない語として数える
    const texts = await shownTexts(page);
    const known = [...(await answeredOf(page)), ...strings].join("\n");
    const latinWords = new Set(known.match(latinWord));
    return texts.flatMap((text) =>
      [
        ...new Set([
          ...text.split(separators).filter((word) => word !== "" && !isMadeOf(word, known, maxPieces)),
          ...(text.match(latinWord) ?? []).filter((word) => !latinWords.has(word)),
        ]),
      ].map((word) => `${word}（${text}）`),
    );
  };
}
