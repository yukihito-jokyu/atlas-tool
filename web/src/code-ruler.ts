// コードの欄の幅を決めるために、見えない所に並べる行を選ぶ。
// 見えている行だけを描くと横の幅が行ごとに変わるので、最も長い行に幅を合わせる。
// すべての行を並べると、上限に近いファイルで開くときに画面が止まる

// 幅を測るのに並べる行の数。見積もりがフォントでずれても、最も長い行がこの中に入るよう多めにする
const rulerLines = 32;

// 並べる行を選ぶためだけの見積もり。幅はブラウザに測らせる
const tabWidth = 4;
const wideWidth = 2;
// これより後ろの文字は、全角か絵文字として見積もる
const firstWide = 0x11_00;

function estimateWidth(text: string) {
  let width = 0;
  for (const char of text) {
    if (char === "\t") {
      width += tabWidth;
    } else {
      width += (char.codePointAt(0) ?? 0) >= firstWide ? wideWidth : 1;
    }
  }
  return width;
}

export function rulerOf(texts: string[]) {
  return texts
    .map((text) => ({ text, width: estimateWidth(text) }))
    .toSorted((a, b) => b.width - a.width)
    .slice(0, rulerLines)
    .map(({ text }) => text)
    .join("\n");
}
