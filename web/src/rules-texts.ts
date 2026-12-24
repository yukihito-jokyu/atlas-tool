// 構造のルールの画面の文（RUL-03、RUL-08）。API は理由を種類で返し、文は画面で決める
import type { RuleItem, RuleProblemItem } from "./api-types";

// RUL-08。atlas.yml の書き方の誤りの理由（domain.RuleReason）ごとの文。key は、unknown-key と duplicate-key の鍵
const problemTexts: Record<string, (key: string) => string> = {
  yaml: () => "YAML として読めません。字下げ、: の後の空白、かっこの閉じ忘れを確かめてください",
  documents: () => "--- で文書を 2 つ以上書いています。文書は 1 つにしてください",
  alias: () => "アンカー（&）か別名（*）を書いています。atlas.yml では使えません",
  top: () => "一番上は、layers: と rules: の鍵と値の組で書いてください",
  "unknown-key": (key) =>
    `${key} は書けない鍵です。一番上には layers と rules を、ルールには name、kind、deny を書けます`,
  "duplicate-key": (key) => `${key} を 2 度書いています`,
  layers: () => "layers には、フォルダか、同じ層のフォルダを [ ] でまとめたものを並べてください",
  "layer-twice": () => "同じフォルダを layers に 2 度書いています",
  rules: () => "rules に、ルールを 1 つ以上、- name: で並べてください",
  name: () => "ルールの name がないか、空です。画面に出す名前を文字で書いてください",
  "kind-or-deny": () => "ルールには、kind と deny のどちらか 1 つを書いてください",
  kind: () => "kind に書けるのは layer-order か has-test です",
  "no-layers": () => "kind: layer-order のルールを確かめるには、layers が要ります",
  deny: () => "deny は「A -> B」の形で、A と B にフォルダを 1 つずつ書いてください",
  folder: () =>
    "フォルダの書き方が違います。リポジトリの一番上から / で区切って書き、. と .. や、import path に使えない文字を書かないでください",
};

export function problemText({ reason, key }: RuleProblemItem) {
  // toString のような、Object から受け継いだ名前を、文の関数と取り違えない
  const text = Object.hasOwn(problemTexts, reason) ? problemTexts[reason] : undefined;
  return text?.(key) ?? "書き方が違います";
}

// atlas.yml があるのに読めない理由（usecase.UnreadableReason）ごとの文
const unreadableTexts: Record<string, string> = {
  outside:
    "atlas.yml が、リポジトリの外か、絶対パスを指すリンクです。atlas は、リポジトリの中を相対パスで指すリンクだけをたどります。",
  loop: "atlas.yml のリンクが輪になっていて、指す先のファイルにたどり着けません。",
  "not-file": "atlas.yml が、ファイルでなく、フォルダなどになっています。",
  "too-large": "atlas.yml が 4MB より大きいので、読みません。",
};

export function unreadableText(reason: string) {
  const text = Object.hasOwn(unreadableTexts, reason) ? unreadableTexts[reason] : undefined;
  return `${text ?? "atlas.yml を読めません。"}直したら、この画面を開き直してください。`;
}

// 守れているか。unchecked は、テストを解析しない設定なので、has-test を確かめていないこと
export type RuleState = "kept" | "violated" | "unchecked";

export function ruleState(rule: RuleItem): RuleState {
  if (rule.unchecked) {
    return "unchecked";
  }
  return (rule.violations ?? []).length === 0 ? "kept" : "violated";
}

// 2 つなら「a と b」、3 つ以上なら「a、b と c」にする
function joined(items: string[]) {
  return items.length <= 1 ? items.join("") : `${items.slice(0, -1).join("、")} と ${items.at(-1)}`;
}

// RUL-03。守れているルールの理由。確かめたものの数か、deny の A が使っているフォルダを書く
export function keptText(rule: RuleItem) {
  const checked = rule.checked.toLocaleString();
  switch (rule.kind) {
    case "layer-order": {
      return rule.checked === 0
        ? "layers に書いたフォルダどうしの import はありません"
        : `${checked}件の import をすべて確かめました`;
    }
    case "deny": {
      const used = rule.used ?? [];
      if (rule.matched === 0) {
        return `${rule.from} に当たるパッケージがありません。deny に書いたフォルダを確かめてください`;
      }
      // used は、リポジトリの中のパッケージだけで、標準ライブラリなどは入らない
      return used.length === 0
        ? `${rule.from} は、リポジトリの中のパッケージを import していません`
        : `${rule.from} が使うのは ${joined(used)} です`;
    }
    case "has-test": {
      return `${checked}個のパッケージのすべてにテストがあります`;
    }
    default: {
      return "守れています";
    }
  }
}

export const uncheckedText =
  "テストを解析しない設定なので、確かめていません。プロジェクトの設定でテストを解析すると確かめます";

// RUL-03。import の違反の理由。同じフォルダの組の import は、1 つにまとめて書く
export function violatedImports(rule: RuleItem) {
  const pairs = new Set((rule.violations ?? []).map(({ dir, imported }) => `${dir} → ${imported}`));
  return `違反の import: ${[...pairs].join("、")}`;
}

// ルールの確認の見出しの横に出す、守れている数
export function keptCount(rules: RuleItem[]) {
  const states = rules.map((rule) => ruleState(rule));
  const kept = states.filter((state) => state === "kept").length;
  const unchecked = states.filter((state) => state === "unchecked").length;
  const count = `${rules.length}件中 ${kept}件を守れています`;
  return unchecked === 0 ? count : `${count}（${unchecked}件は確かめていません）`;
}
