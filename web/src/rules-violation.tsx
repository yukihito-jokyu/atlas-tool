// RUL-06。import の違反の場所を並べ、押すと、左の atlas.yml の欄を原因の行のコードに替える（画面案 Fin-RulesViolation）
import { useCallback, useEffect, useLayoutEffect, useRef } from "react";
import type { MouseEvent } from "react";

import type { CodeResponse, RuleItem } from "./api-types";
import { leavePlace, onLeavePlace } from "./code-place";
import { CodeView } from "./code-view";
import { CodeOf } from "./file-code";
import type { OpenedPlace } from "./rules-places";
import { graphHref, screenParamsHref } from "./screens";
import { ReloadableWith } from "./state-view";
import type { Retry } from "./state-view";

// 新しいタブで開くときは、今のコードの欄を離れない
function leaving(href: string, { file, line }: OpenedPlace) {
  return (event: MouseEvent) => {
    if (!(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)) {
      leavePlace(href, file, line);
    }
  };
}

// テストがない違反の場所は、理由のフォルダのリンクが「つながり」で開くので、ここには並べない。
// 同じ行が 2 つのルールに違反していれば、どちらの場所も開いた場所として示す
export function ViolationPlaces({ rule, opened }: { rule: RuleItem; opened: OpenedPlace | null }) {
  const violations = rule.violations ?? [];
  if (rule.kind === "has-test" || violations.length === 0) {
    return null;
  }
  return (
    <ul className="rule-places" aria-label={`${rule.name} の違反の場所`}>
      {violations.map(({ file, line, imported }, i) => {
        const href = screenParamsHref({ file, line: String(line) });
        return (
          // 1 行に import を 2 つ書くこともできるので、順番で見分ける
          // oxlint-disable-next-line react/no-array-index-key
          <li key={i}>
            <a
              href={href}
              aria-current={(opened?.file === file && opened.line === line) || undefined}
              onClick={leaving(href, { file, line })}
            >
              <b>
                {file}:{line}
              </b>
              <span>{imported} を import</span>
            </a>
          </li>
        );
      })}
    </ul>
  );
}

type CodeProps = Retry & OpenedPlace & { onLeave: () => void };

function PlaceCode({ file, line, onLeave, ...retry }: CodeProps) {
  const view = useRef<HTMLDivElement>(null);
  // 場所の並びが長いときと、狭い幅で欄が縦に並ぶときは、押した場所までページを送ってあり、この欄が画面の外にあることがある。
  // 欄の上端は読む前と後で動かないので、読み終わるのを待たずに送る。
  useLayoutEffect(() => {
    view.current?.scrollIntoView({ block: "nearest" });
    // line は使わないが、同じファイルの別の行に移ったときも送るために入れる
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [line]);
  // 開いている場所を押し直すと、URL が変わらず、上の effect が動かない
  useEffect(
    () =>
      onLeavePlace((_, to, n) => {
        if (to === file && n === line) {
          view.current?.scrollIntoView({ block: "nearest" });
        }
      }),
    [file, line],
  );
  // 「atlas.yml へ戻る」でもブラウザの「戻る」でも、この欄は消える。中にあったフォーカスは、消える前に左の欄に移し、BODY に落とさない。
  // 「もう一度読み込む」で読み直した後は、フォーカスがこの欄の外側の、ReloadableWith の預け先に残るので、そこも見る。
  // 読み直すときも預け先にフォーカスがあるまま消えるが、預け先は残るので、React が描き直した後にフォーカスを預け先へ戻す
  useLayoutEffect(() => {
    const holder = view.current?.parentElement;
    return () => {
      if (holder?.contains(document.activeElement)) {
        onLeave();
      }
    };
  }, [onLeave]);
  const show = useCallback(
    (code: CodeResponse, path: string) => (
      <CodeView
        path={path}
        lines={code.lines ?? []}
        functions={code.functions?.length ?? 0}
        types={code.types}
        selected={null}
        line={line}
        changed={code.changed}
        // 下線の名前は、右の図で定義先を選ぶものなので、図のないこの画面では付けない
        definitions={[]}
        paramsOf={() => ({})}
        hint=""
        foot={
          <p className="rules-code-foot">
            <span>{line.toLocaleString()}行目の import が、ルールに違反しています。</span>
            <a href={graphHref({ unit: "file", file: path, line: String(line) })}>つながりで見る</a>
          </p>
        }
      />
    ),
    [line],
  );
  const back = screenParamsHref({ file: "", line: "" });
  // コードを読む間と読めないときも戻れるよう、コードの欄の外に置く
  return (
    <div ref={view} className="rules-code">
      <a className="rules-code-back" href={back} onClick={leaving(back, { file: "", line: 0 })}>
        atlas.yml へ戻る
      </a>
      <CodeOf {...retry} file={file} show={show} />
    </div>
  );
}

// 同じファイルの別の行に移るときは、コードを読み直さない
export function ViolationCode({ opened, onLeave }: { opened: OpenedPlace; onLeave: () => void }) {
  return <ReloadableWith key={opened.file} view={PlaceCode} args={{ ...opened, onLeave }} />;
}
