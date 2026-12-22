// DIF-12。流すテストのコマンドと、テストがない場所の数
import { useId } from "react";

import type { ChangesResponse } from "./api-types";
import { filesOf, filesText } from "./changes-test-files";
import { CopyButton } from "./copy-button";
import { WarningIcon } from "./icons";
import { cutOf } from "./map-views";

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
