// HOT-09。画面案 Fin-Hotspot の「model/order.go でできること」
import type { ReactNode } from "react";

import type { CodeResponse, HotspotItem } from "./api-types";
import { InfoIcon, WarningIcon } from "./icons";
import { graphHref } from "./screens";

type Action = { key: string; kind: "untested" | "unused"; title: string; text: string; href: string };

// Go の決まりで、大文字で始まる名前は、パッケージの外から使える
function isExported(name: string) {
  return /^\p{Lu}/u.test(name);
}

// "(*example/internal/model.Order).ItemCount" を "Order.ItemCount" にする。レシーバーのない関数は、そのまま name を返す
function receiverName(fullName: string, name: string) {
  const receiver = /^\(\*?(?:.*\/)?[^./[]+\.([^)]+)\)\./u.exec(fullName)?.[1];
  return receiver === undefined ? name : `${receiver}.${name}`;
}

function unusedActionsOf(path: string, code: CodeResponse): Action[] {
  const actions: Action[] = [];
  // 解析の後に書き換えたファイルでも出す。行は解析したときのもので、移る先の「つながり」も解析の結果で開くからである
  const unusedUses = (code.uses ?? []).filter(({ unused }) => unused);
  const counts = new Map<string, number>();
  for (const { name } of unusedUses) {
    counts.set(name, (counts.get(name) ?? 0) + 1);
  }
  for (const { name, line, function: fullName } of unusedUses) {
    // 画面案のとおり名前だけで書き、同じ名前が並ぶときだけ、区別できるように型を添える
    const shown = (counts.get(name) ?? 0) > 1 ? receiverName(fullName, name) : name;
    actions.push({
      key: fullName,
      kind: "unused",
      title: `${shown} を消せるか確かめる`,
      text: isExported(name)
        ? "どのファイルからも呼ばれていません。外のリポジトリから使われていなければ消せます"
        : "どのファイルからも呼ばれていません。export していないので、外のリポジトリからも使えません",
      href: graphHref({ unit: "function", file: path, function: fullName, line: String(line) }),
    });
  }
  return actions;
}

function actionsOf({ path, users, tested }: HotspotItem, code: CodeResponse): Action[] {
  const functions = code.functions ?? [];
  const actions: Action[] = [];
  // 関数のないファイルは、いつも「テストなし」になるが、テストする関数がない
  if (!tested && functions.length > 0) {
    actions.push({
      key: "untested",
      kind: "untested",
      title: "テストを足す",
      text: users > 0 ? `${users.toLocaleString()}ファイルが使っていますが、テストがありません` : "テストがありません",
      href: graphHref({ unit: "file", file: path }),
    });
  }
  actions.push(...unusedActionsOf(path, code));
  return actions;
}

// 画面案の「model/order.go」のとおり、パスの最後の 2 つで書く
const nameParts = 2;

const icons: Record<Action["kind"], ReactNode> = { untested: <WarningIcon />, unused: <InfoIcon /> };

function noneText(code: CodeResponse) {
  return (code.functions ?? []).length === 0
    ? "関数がないので、足すテストも、使われていない関数もありません。"
    : "テストがあり、使われていない関数もありません。";
}

export function HotspotActions({ hotspot, code }: { hotspot: HotspotItem; code: CodeResponse }) {
  const actions = actionsOf(hotspot, code);
  const name = hotspot.path.split("/").slice(-nameParts).join("/");
  return (
    <section className="hotspot-actions" aria-labelledby="hotspot-actions-title">
      {/* 件数も見出しの名前に入れ、見出しでたどったときにも聞こえるようにする */}
      <h2 id="hotspot-actions-title">
        {name} でできること <span>{actions.length.toLocaleString()}件</span>
      </h2>
      {actions.length === 0 ? (
        <p className="hotspot-actions-none">{noneText(code)}</p>
      ) : (
        <ul>
          {actions.map(({ key, kind, title, text, href }) => (
            <li key={key} data-kind={kind}>
              {icons[kind]}
              <span>
                <a href={href}>{title}</a>
                <span className="hotspot-action-text">{text}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
