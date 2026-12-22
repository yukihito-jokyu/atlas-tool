// DIF-12。流すテストのコマンドと、テストがない場所の数
import { useId } from "react";

import type { ChangesResponse, ChangeTest } from "./api-types";
import { CopyButton } from "./copy-button";
import { WarningIcon } from "./icons";
import { cutOf } from "./map-views";

// 文が長くなりすぎないよう、ファイルは初めの 5 つだけを書く
const shownFiles = 5;

function filesOf(tests: ChangeTest[]) {
  const counts = new Map<string, number>();
  for (const { file } of tests) {
    counts.set(file, (counts.get(file) ?? 0) + 1);
  }
  return [...counts];
}

function filesText(files: Array<[string, number]>) {
  const named = files.slice(0, shownFiles).map(([file, count]) => `${file}（${count.toLocaleString()} 件）`);
  const rest = files.length - named.length;
  return `${named.join("、")}${rest > 0 ? `、ほか ${rest.toLocaleString()} ファイル` : ""}が対象です。`;
}

export function ChangeTests({ data }: { data: ChangesResponse }) {
  const heading = useId();
  const tests = data.tests ?? [];
  const files = filesOf(tests);
  const { untested } = data.counts;
  // テストがない場所の数は、確認する場所と同じく、たどった段までのもの
  const cut = data.deeper > 0 ? `（${cutOf(data.depth)}）` : "";

  return (
    <section className="place-list" aria-labelledby={heading}>
      <div className="place-head">
        <h2 id={heading}>流すテスト</h2>
        {tests.length > 0 && (
          <p className="place-count">
            {files.length.toLocaleString()} ファイル · {tests.length.toLocaleString()} 件
          </p>
        )}
      </div>
      {tests.length === 0 ? (
        <p className="changes-tests-text">変更を確かめるテストは、見つかりませんでした。</p>
      ) : (
        <>
          <div className="changes-command">
            <code>{data.testCommand}</code>
            <CopyButton label="写す" what="流すテストのコマンド" textOf={() => data.testCommand} />
          </div>
          <p className="changes-tests-text">{filesText(files)}</p>
        </>
      )}
      {tests.length > 0 && !data.worktree && !data.current && (
        <p className="changes-tests-text changes-tests-note">
          コマンドは、作業中のフォルダのコードで流します。{data.branch} に切り替えてから流してください。
        </p>
      )}
      {untested > 0 && (
        <p className="changes-tests-text changes-untested">
          <WarningIcon />
          テストがない {untested.toLocaleString()} か所{cut}は、手で動かして確かめてください。
        </p>
      )}
    </section>
  );
}
