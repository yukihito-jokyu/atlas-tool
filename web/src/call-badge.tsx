import { WarningIcon } from "./icons";

// 関数の木と、「直したら見る場所」の行に出す、段、テスト、入口の印
export function Badge({ kind, text }: { kind: string; text: string }) {
  return (
    <span className="call-badge" data-kind={kind}>
      {text}
    </span>
  );
}

// 注意するファイルの、テストの有無の印
export function TestedBadge({ tested }: { tested: boolean }) {
  return tested ? (
    <Badge kind="test" text="あり" />
  ) : (
    <span className="call-badge" data-kind="untested">
      <WarningIcon />
      なし
    </span>
  );
}
