// 画面案 Fin-Report の、含める内容と報告の下書き。GitHub が Markdown を表示するのと同じ要素で描く
import { useContext } from "react";

import type { ChangesResponse } from "./api-types";
import { unchangedText } from "./changes-unchanged";
import { Switch } from "./map-switches";
import { canReport, DraftContext, useIncludes } from "./report-draft";
import type { Block, Inline } from "./report-text";
import { StateView } from "./state-view";

function Inlines({ inlines }: { inlines: Inline[] }) {
  return inlines.map(({ kind, value }, i) =>
    // 並びは変わらず、同じ文が何度も出る
    // oxlint-disable-next-line react/no-array-index-key
    kind === "code" ? <code key={i}>{value}</code> : value,
  );
}

// GitHub が Markdown を表示するのと同じ要素で描く
function BlockView({ block }: { block: Block }) {
  switch (block.kind) {
    case "heading": {
      return <h3>{block.text}</h3>;
    }
    case "title": {
      return <h2>{block.text}</h2>;
    }
    case "paragraph": {
      return (
        <p>
          <Inlines inlines={block.inlines} />
        </p>
      );
    }
    case "list": {
      return (
        <ul>
          {block.items.map((item, i) => (
            // oxlint-disable-next-line react/no-array-index-key
            <li key={i}>
              <Inlines inlines={item} />
            </li>
          ))}
        </ul>
      );
    }
    case "command": {
      return (
        <pre>
          <code>{block.value}</code>
        </pre>
      );
    }
    case "diff": {
      return (
        <pre>
          <code>{block.lines.join("\n")}</code>
        </pre>
      );
    }
  }
}

// 画面案のとおり、つまみのスイッチで選ぶ。変えると、下書きと写す文がすぐに変わる
function IncludeSwitches() {
  return (
    <fieldset className="report-options">
      <legend>含める内容</legend>
      <div className="report-switches">
        {useIncludes().map(({ label, on, set }) => (
          <Switch key={label} label={label} checked={on} onChange={set} />
        ))}
      </div>
    </fieldset>
  );
}

export function ReportResult({ data }: { data: ChangesResponse }) {
  const blocks = useContext(DraftContext);
  if (!canReport(data)) {
    return <StateView kind="empty" {...unchangedText(data)} />;
  }
  return (
    <>
      <IncludeSwitches />
      <section className="report-draft" aria-label="報告の下書き">
        {blocks.map((block, i) => (
          // oxlint-disable-next-line react/no-array-index-key
          <BlockView key={i} block={block} />
        ))}
      </section>
      <p className="report-note">
        変更の確認の結果を、PR のコメントにそのまま貼れる文にします。レビューする人も同じ一覧で確かめられます。
      </p>
    </>
  );
}
