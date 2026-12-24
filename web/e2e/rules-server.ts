// 「構造のルール」の e2e が使う答え（#13）
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { RuleItem, RulesResponse } from "../src/api-types";
import { answer } from "./switch-server";

export const hash = "/#/rules?project=shop-api";

// testdata/sample の atlas.yml。Go の TestRunChecksTheRulesOfTheSample で、本物の API がこの中身と
// 下の layers を返し、ルールの結果が expected.json の rules と同じになることを確かめている
export const sourceLines = [
  "# 層の順番。上の層は下の層だけを使える",
  "layers:",
  "  - cmd/api",
  "  - internal/handler",
  "  - internal/order",
  "  - [internal/auth, internal/payment, internal/db]",
  "  - internal/model",
  "",
  "rules:",
  "  - name: 下の層から上の層を使わない",
  "    kind: layer-order",
  "  - name: handler は db を直接使わない",
  "    deny: internal/handler -> internal/db",
  "  - name: model はほかの internal を使わない",
  "    deny: internal/model -> internal/*",
  "  - name: どのパッケージにもテストを置く",
  "    kind: has-test",
];
const source = `${sourceLines.join("\n")}\n`;

export const layers = [
  ["cmd/api"],
  ["internal/handler"],
  ["internal/order"],
  ["internal/auth", "internal/payment", "internal/db"],
  ["internal/model"],
];

// atlas.yml の rules の種類と deny の A、B。名前と結果は expected.json から読む
const kinds: Array<Pick<RuleItem, "kind" | "from" | "to">> = [
  { kind: "layer-order", from: "", to: "" },
  { kind: "deny", from: "internal/handler", to: "internal/db" },
  { kind: "deny", from: "internal/model", to: "internal/*" },
  { kind: "has-test", from: "", to: "" },
];

const sampleResults: RuleItem[] = expected.rules.map(({ name, checked, matched, used, violations }, i) => ({
  name,
  kind: kinds[i]?.kind ?? "",
  from: kinds[i]?.from ?? "",
  to: kinds[i]?.to ?? "",
  unchecked: false,
  checked,
  matched,
  used,
  violations: violations.map((v) => ({ ...v, package: `shop-api/${v.dir}` })),
}));

export const sampleRules: RulesResponse = {
  state: "checked",
  unreadable: "",
  source,
  layers,
  results: sampleResults,
  problems: [],
  example: "",
};

// テストを解析しない設定のときの答え。has-test だけを確かめない
export const uncheckedRules: RulesResponse = {
  ...sampleRules,
  results: sampleResults.map((rule) =>
    rule.kind === "has-test"
      ? Object.assign(structuredClone(rule), { unchecked: true, checked: 0, violations: [] })
      : rule,
  ),
};

// deny の A を internal/models と書き損じ、当たるパッケージがない答え
export const misspelledRules: RulesResponse = {
  ...sampleRules,
  results: sampleResults.map((rule) =>
    rule.from === "internal/model"
      ? Object.assign(structuredClone(rule), { from: "internal/models", matched: 0 })
      : rule,
  ),
};

// handler が db を 2 つのファイルで import し、model が order と handler を import した答え
// place は「ファイル:行」
function importViolation(dir: string, imported: string, place: string) {
  const [file = "", line = ""] = place.split(":");
  return { package: `shop-api/${dir}`, dir, imported, file, line: Number(line) };
}

export const violatedRules: RulesResponse = {
  ...sampleRules,
  results: sampleResults.map((rule, i) => {
    if (i === 0) {
      return Object.assign(structuredClone(rule), {
        violations: [
          importViolation("internal/model", "internal/handler", "internal/model/order.go:4"),
          importViolation("internal/model", "internal/order", "internal/model/order.go:5"),
        ],
      });
    }
    if (i === 1) {
      return Object.assign(structuredClone(rule), {
        used: ["internal/auth", "internal/db", "internal/order"],
        violations: [
          importViolation("internal/handler", "internal/db", "internal/handler/order.go:7"),
          importViolation("internal/handler", "internal/db", "internal/handler/quote.go:8"),
        ],
      });
    }
    return rule;
  }),
};

// 2 行目に書けない鍵を書き、YAML として読めない誤りもある答え（行がわからない誤りと、知らない理由も混ぜる）
export const invalidRules: RulesResponse = {
  state: "invalid",
  unreadable: "",
  source: "layers:\n  rule: x\n# end\n",
  layers: [],
  results: [],
  problems: [
    { line: 2, reason: "unknown-key", key: "rule" },
    { line: 3, reason: "folder", key: "" },
    { line: 0, reason: "yaml", key: "" },
    { line: 3, reason: "someday", key: "" },
  ],
  example: "",
};

// internal/adapter/atlasyml の TestParseCountsLinesByEveryLineBreak と同じ中身と誤りの行。
// かっこを閉じ忘れると、誤りは最後の改行の後の行を指す
export const endOfFileRules: RulesResponse = {
  state: "invalid",
  unreadable: "",
  source: "layers: [a, b\n",
  layers: [],
  results: [],
  problems: [{ line: 2, reason: "yaml", key: "" }],
  example: "",
};

// CR、CRLF、U+2028 も、YAML の部品と同じく改行として数える
export const lineBreakRules: RulesResponse = {
  state: "invalid",
  unreadable: "",
  source: "layers:\r  - a\r\n# x\u2028rule: x\n",
  layers: [],
  results: [],
  problems: [
    { line: 1, reason: "rules", key: "" },
    { line: 4, reason: "unknown-key", key: "rule" },
  ],
  example: "",
};

// testdata/sample から atlas.yml を除いて解析したときの例。Go の TestRunMakesAnExampleThatChecksAsItIs で、本物の API が
// この例を返し、そのまま atlas.yml に置くと違反なく確かめられることを確かめている
export const exampleLines = [
  "layers:",
  "  - cmd/api",
  "  - internal/handler",
  "  - [internal/auth, internal/order]",
  "  - [internal/db, internal/model, internal/payment]",
  "",
  "rules:",
  "  - name: 下の層から上の層を使わない",
  "    kind: layer-order",
];
export const example = `${exampleLines.join("\n")}\n`;

export const missingRules: RulesResponse = {
  state: "missing",
  unreadable: "",
  source: "",
  layers: [],
  results: [],
  problems: [],
  example,
};

// 層に入れるパッケージがないリポジトリ（一番上のパッケージしかないときなど）の例。Go の
// TestRunLeavesFoldersThatAtlasYmlCannotNameOutOfTheExample で、本物の API がこの例を返すことを確かめている
export const hasTestExample = "rules:\n  - name: どのパッケージにもテストを置く\n    kind: has-test\n";

export const hasTestMissingRules: RulesResponse = { ...missingRules, example: hasTestExample };

export function unreadableRules(reason: string): RulesResponse {
  return { ...missingRules, state: "unreadable", unreadable: reason, example: "" };
}

export async function open(page: Page, found: RulesResponse | number = sampleRules) {
  await answer(page);
  const asked: string[] = [];
  await page.route("/api/projects/shop-api/rules", async (route) => {
    asked.push(route.request().url());
    await (typeof found === "number" ? route.fulfill({ status: found }) : route.fulfill({ json: found }));
  });
  await page.goto(hash);
  return { asked };
}
