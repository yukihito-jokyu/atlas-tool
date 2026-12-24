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

const sampleResults: RuleItem[] = expected.rules.map(({ name, checked, used, violations }, i) => ({
  name,
  kind: kinds[i]?.kind ?? "",
  from: kinds[i]?.from ?? "",
  to: kinds[i]?.to ?? "",
  unchecked: false,
  checked,
  used,
  violations: violations.map((v) => ({ ...v, package: `shop-api/${v.dir}` })),
}));

export const sampleRules: RulesResponse = {
  state: "checked",
  source,
  layers,
  results: sampleResults,
  problems: [],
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

// 2 行目に書けない鍵を書き、YAML として読めない誤りもある答え（行がわからない誤りと、知らない理由も混ぜる）
export const invalidRules: RulesResponse = {
  state: "invalid",
  source: "layers:\n  rule: x\n# end\n",
  layers: [],
  results: [],
  problems: [
    { line: 2, reason: "unknown-key", key: "rule" },
    { line: 3, reason: "folder", key: "" },
    { line: 0, reason: "yaml", key: "" },
    { line: 3, reason: "someday", key: "" },
  ],
};

export const missingRules: RulesResponse = { state: "missing", source: "", layers: [], results: [], problems: [] };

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
