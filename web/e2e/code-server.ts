import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { CodeResponse, CodeToken } from "../src/api-types";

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

// 関数と型は、expected.json の service.go のもの
export function serviceCode(): CodeResponse {
  return {
    lines: serviceLines.map((line) => tokensOf(line)),
    functions: expected.functions
      .filter((fn) => fn.file === servicePath)
      .map(({ fullName, startLine, endLine }) => ({ fullName, startLine, endLine })),
    types: expected.types.filter((type) => type.file === servicePath).length,
    changed: false,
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
