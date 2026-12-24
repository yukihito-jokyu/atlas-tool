// NFR-04。画面に出ている文が、API の応答（関数のコメントと解析結果）と、画面のコードに書いた定型文だけでできているかを確かめる
import type { Page } from "@playwright/test";
import { parseSync, Visitor } from "vite";

// 句読点、記号、数字、空白で切った語ごとに比べる。名前と数を差し込んだ定型文も、語に分ければ定型文の語になる
const separators = /[\s\p{P}\p{S}\p{N}]+/u;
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

// 応答と web/src の文字列を語に切ったもの。firsts と lasts は、文字列の最初と最後の語
type Known = { words: Set<string>; firsts: Set<string>; lasts: Set<string>; latinWords: Set<string> };

function knownOf(strings: string[]): Known {
  const known: Known = { words: new Set(), firsts: new Set(), lasts: new Set(), latinWords: new Set() };
  for (const string of strings) {
    const words = string.split(separators);
    for (const word of words) {
      known.words.add(word);
    }
    known.firsts.add(words[0] ?? "");
    known.lasts.add(words.at(-1) ?? "");
    for (const word of string.match(latinWord) ?? []) {
      known.latinWords.add(word);
    }
  }
  return known;
}

// 語は、1 つの文字列の語か、ある文字列の最後の語に別の文字列の最初の語が切れ目なく続いたもの（「ファイルを読む」と
// 「を進めています」）。3 つ以上が続く語は今の画面になく、認めると短い文字列をつないだ作り文を見逃す
function isMadeOf(word: string, known: Known): boolean {
  if (known.words.has(word)) {
    return true;
  }
  for (let end = 1; end < word.length; end += 1) {
    if (known.lasts.has(word.slice(0, end)) && known.firsts.has(word.slice(end))) {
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
    const known = knownOf([...(await answeredOf(page)), ...strings]);
    return texts.flatMap((text) =>
      [
        ...new Set([
          ...text.split(separators).filter((word) => word !== "" && !isMadeOf(word, known)),
          ...(text.match(latinWord) ?? []).filter((word) => !known.latinWords.has(word)),
        ]),
      ].map((word) => `${word}（${text}）`),
    );
  };
}
