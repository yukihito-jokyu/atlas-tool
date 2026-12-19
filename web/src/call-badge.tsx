// 関数の木と、「直したら見る場所」の行に出す、段、テスト、入口の印
export function Badge({ kind, text }: { kind: string; text: string }) {
  return (
    <span className="call-badge" data-kind={kind}>
      {text}
    </span>
  );
}
