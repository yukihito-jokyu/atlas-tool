import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { CodeDefinition, CodeResponse, CodeToken } from "../src/api-types";

export const servicePath = "internal/order/service.go";

// testdata/sample の internal/order/service.go。色分けそのものは Go のテストで確かめる
const serviceLines = [
  "package order",
  "",
  "import (",
  '\t"context"',
  '\t"fmt"',
  "",
  '\t"shop-api/internal/model"',
  '\t"shop-api/internal/payment"',
  ")",
  "",
  "// Service は注文の受付をまとめる。",
  "type Service struct {",
  "\trepo    Repository",
  "\tpayment *payment.Client",
  "}",
  "",
  "// PlaceOrder は注文を検証し、保存して決済する。",
  "func (s *Service) PlaceOrder(ctx context.Context, in Input) (*model.Order, error) {",
  "\tif err := Validate(in); err != nil {",
  '\t\treturn nil, fmt.Errorf("validate: %w", err)',
  "\t}",
  "\to := newOrder(in)",
  "\to.Total = CalcTotal(o.Items)",
  "\tif err := s.repo.Save(ctx, o); err != nil {",
  "\t\treturn nil, err",
  "\t}",
  "\tif err := s.payment.Charge(ctx, o.ID, o.Total); err != nil {",
  "\t\treturn nil, err",
  "\t}",
  "\treturn o, nil",
  "}",
];

// API と同じく、行ごとに、コメントと文字列とそれ以外に分ける
export function tokensOf(line: string): CodeToken[] {
  if (line.trimStart().startsWith("//")) {
    return [{ text: line, kind: "comment" }];
  }
  return line
    .split(/("[^"]*")/u)
    .filter((text) => text !== "")
    .map((text) => ({ text, kind: text.startsWith('"') ? "string" : "" }));
}

// expected.json の refs の名前を、字句から分ける。refs の列はバイトの位置だが、名前のある行は ASCII だけなので、文字の位置と同じ
function withRefs(file: string, n: number, tokens: CodeToken[], definitions: CodeDefinition[]): CodeToken[] {
  const refs = expected.refs.filter((ref) => ref.file === file && ref.line === n);
  let at = 1;
  return tokens.flatMap((token) => {
    const start = at;
    at += token.text.length;
    const inside = refs.filter((ref) => token.kind === "" && ref.column >= start && ref.column < at);
    if (inside.length === 0) {
      return [token];
    }
    const parts: CodeToken[] = [];
    let cut = 0;
    for (const ref of inside) {
      const from = ref.column - start;
      definitions.push({ file: ref.definedIn, line: ref.definedLine, function: ref.function });
      parts.push(
        { text: token.text.slice(cut, from), kind: "" },
        { text: ref.name, kind: "", definition: definitions.length - 1 },
      );
      cut = from + ref.name.length;
    }
    parts.push({ text: token.text.slice(cut), kind: "" });
    return parts.filter(({ text }) => text !== "");
  });
}

// 関数と型は、expected.json の service.go のもの
export function serviceCode(): CodeResponse {
  const definitions: CodeDefinition[] = [];
  return {
    lines: serviceLines.map((line, i) => withRefs(servicePath, i + 1, tokensOf(line), definitions)),
    functions: expected.functions
      .filter((fn) => fn.file === servicePath)
      .map(({ fullName, startLine, endLine }) => ({ fullName, startLine, endLine })),
    types: expected.types.filter((type) => type.file === servicePath).length,
    changed: false,
    definitions,
    uses: [],
  };
}

// service.go のほかは、expected.json の関数の終わりまでの空の行と、その関数を返す
export function sampleCode(file: string): CodeResponse {
  if (file === servicePath) {
    return serviceCode();
  }
  const functions = expected.functions
    .filter((fn) => fn.file === file)
    .map(({ fullName, startLine, endLine }) => ({ fullName, startLine, endLine }));
  const types = expected.types.filter((type) => type.file === file);
  const lines = Math.max(1, ...functions.map(({ endLine }) => endLine), ...types.map(({ line }) => line));
  return {
    lines: Array.from({ length: lines }, () => []),
    functions,
    types: types.length,
    changed: false,
    definitions: [],
    uses: [],
  };
}

// 答えを差し替え、問い合わせた file を記録する
export async function answerCode(page: Page, answer: (file: string) => { status: number; json: unknown }) {
  const asked: string[] = [];
  await page.route("/api/projects/*/code*", async (route) => {
    const file = new URL(route.request().url()).searchParams.get("file") ?? "";
    asked.push(file);
    await route.fulfill(answer(file));
  });
  return asked;
}
