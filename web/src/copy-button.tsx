import { useState } from "react";

import { hideToast, showToast } from "./toast";

// 書き込みは押した順に終わるとは限らないので、最後に押した分の結果だけを知らせる
let latest = 0;

type CopyButtonProps = { label: string; what: string; textOf: () => string; disabled?: boolean };

// NAV-05。textOf は写す文を作る。what は、写したと知らせるものの名前
export function CopyButton({ label, what, textOf, disabled = false }: CopyButtonProps) {
  const [failed, setFailed] = useState(false);

  async function copy() {
    latest += 1;
    const own = latest;
    setFailed(false);
    // 次が写せなかったとき、前の「写しました」を残さない
    hideToast();
    try {
      await navigator.clipboard.writeText(textOf());
      if (own === latest) {
        showToast(`${what}を写しました`);
      }
    } catch {
      if (own === latest) {
        setFailed(true);
      }
    }
  }

  return (
    <>
      <button type="button" className="copy-button" disabled={disabled} onClick={() => void copy()}>
        {label}
      </button>
      {failed && (
        <p className="copy-failed" role="alert">
          写せませんでした。ブラウザの設定で、クリップボードへの書き込みが許されているかを確かめてください。
        </p>
      )}
    </>
  );
}
