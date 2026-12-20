// DIF-05。差分の下に出す、そのファイルの変更した関数
import type { ChangedFileItem, ChangedFunction, ChangesResponse } from "./api-types";
import { functionTexts } from "./diff-rows";

// 名前を並べるのは、この数まで。残りは、差分の行で見られる
const shownNames = 50;

function Names({ label, functions, after = "" }: { label: string; functions: ChangedFunction[]; after?: string }) {
  return (
    <p>
      {label}{" "}
      {functionTexts(functions.slice(0, shownNames)).map(({ name, how }, i) => (
        // 同じ名前の init がいくつもあることがある
        // oxlint-disable-next-line react/no-array-index-key
        <span key={i}>
          {i > 0 && "、"}
          <b>{name}</b>
          {how}
        </span>
      ))}
      {functions.length > shownNames && ` ほか ${(functions.length - shownNames).toLocaleString()} 件`}
      {after}
    </p>
  );
}

// 変更した関数は、解析が終わるまでわからない
export function ChangedFunctions({
  file,
  functions,
  data,
}: {
  file: ChangedFileItem;
  functions: ChangedFunction[];
  data: ChangesResponse;
}) {
  if (data.state !== "analyzed") {
    return null;
  }
  const tests = functions.filter(({ test }) => test);
  const counted = functions.filter(({ test }) => !test);
  let none = "変更した関数はありません。";
  // UTF-8 でない名前は引用符で終わるので、.go で終わるかより先に見る
  if (data.unread?.includes(file.path)) {
    none = "解析に入っていないので、変更した関数はわかりません。";
  } else if (![file.path, file.oldPath].some((path) => path.endsWith(".go"))) {
    none = "Go のファイルではないので、影響は調べていません。";
  }
  return (
    <div className="diff-foot">
      {functions.length === 0 && <p>{none}</p>}
      {counted.length > 0 && <Names label="変更した関数" functions={counted} />}
      {tests.length > 0 && <Names label="変更したテスト" functions={tests} after="。数には入れていません" />}
    </div>
  );
}
