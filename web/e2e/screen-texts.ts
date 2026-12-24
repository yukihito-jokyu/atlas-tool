// NFR-04。画面に出ている文が、API の応答（関数のコメントと解析結果）と、画面のコードに書いた定型文だけでできているかを確かめる
import type { Page } from "@playwright/test";

// 句読点、記号、数字、空白で切った語ごとに比べる。名前と数を差し込んだ定型文も、語に分ければ定型文の一部になる
const separators = /[\s\p{P}\p{S}\p{N}]+/u;
// 「ファイルを読む」と「を進めています」のように、定型文の 2 つの部分が切れ目なく続く語がある。
// 1 文字ずつに分ければどの語も見つかるので、分けるのは 3 つまで、1 つを 2 文字以上にする
const maxPieces = 3;
const minPiece = 2;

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

async function shownTexts(page: Page) {
  return await page.evaluate(() => {
    const shown: string[] = [];
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
      const text = node.textContent?.trim() ?? "";
      if (text !== "" && node.parentElement?.checkVisibility({ visibilityProperty: true }) === true) {
        shown.push(text);
      }
    }
    return shown;
  });
}

// 圧縮した画面のコードは、日本語の一部を \u3001 のように書くので、元の文字に戻す
function unescaped(code: string) {
  return code.replaceAll(/\\u([\da-f]{4})/giu, (_, hex: string) => String.fromCodePoint(Number.parseInt(hex, 16)));
}

async function codeOf(page: Page) {
  const sources = await page.evaluate(() =>
    [...document.querySelectorAll<HTMLScriptElement>("script[src]")].map((script) => script.src),
  );
  const code = await Promise.all(sources.map(async (source) => await (await page.request.get(source)).text()));
  return unescaped(code.join("\n"));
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
  let code: string | undefined;

  return async function unexplained() {
    code ??= await codeOf(page);
    // 文字を読んだ後に応答を読む。先に読むと、その間に届いた応答で描いた文字を、応答にない語として数える
    const texts = await shownTexts(page);
    const known = [...(await answeredOf(page)), code].join("\n");
    return texts.flatMap((text) =>
      text
        .split(separators)
        .filter((word) => word !== "" && !isMadeOf(word, known, maxPieces))
        .map((word) => `${word}（${text}）`),
    );
  };
}
