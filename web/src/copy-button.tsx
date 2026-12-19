import { useState } from "react";

import { showToast } from "./toast";

// NAV-05。textOf は写す文を作る。what は、写したと知らせるものの名前
export function CopyButton({ label, what, textOf }: { label: string; what: string; textOf: () => string }) {
  const [failed, setFailed] = useState(false);

  async function copy() {
    setFailed(false);
    try {
      await navigator.clipboard.writeText(textOf());
      showToast(`${what}を写しました`);
    } catch {
      setFailed(true);
    }
  }

  return (
    <>
      <button type="button" className="copy-button" onClick={() => void copy()}>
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
