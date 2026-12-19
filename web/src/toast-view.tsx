import { StageDoneIcon } from "./icons";
import { useToast } from "./toast";

// NAV-05。画面案 Fin-Toast。後から入れた文だけが読み上げられるので、出していない間も、空の入れ物を置いておく
export function ToastView() {
  const toast = useToast();
  return (
    <output className="toast">
      {toast && (
        <span key={toast.id}>
          <StageDoneIcon />
          {toast.text}
        </span>
      )}
    </output>
  );
}
