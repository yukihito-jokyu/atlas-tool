// DIF-15。変更の前か後のコードで、読めなかったパッケージの文
import type { ChangesResponse, UnreadablePackage } from "./api-types";

// 名前を並べるのは、この数まで
const shownNames = 3;

export function namesOf(names: string[]) {
  const more = names.length > shownNames ? ` ほか ${(names.length - shownNames).toLocaleString()} 件` : "";
  return `${names.slice(0, shownNames).join("、")}${more}`;
}

const reasons: Record<string, string> = {
  syntax: "構文の誤り",
  type: "型の誤り",
  list: "go がパッケージとして扱えない",
};

// 直す所がわかるように、理由と場所を付ける。使っているパッケージが壊れているときは、そちらを直す
function unreadableText({ package: name, reason, test, file, line, cause }: UnreadablePackage) {
  if (cause) {
    return `${name}（${cause} を読めないため）`;
  }
  const place = file ? `、${file}:${line}` : "";
  return `${name}（${test ? "テストの" : ""}${reasons[reason] ?? "理由はわからない"}${place}）`;
}

// 名前が長いので、1 行に 1 つずつ書く
export function unreadableNames(unreadable: UnreadablePackage[]) {
  const names = unreadable.slice(0, shownNames).map((item) => unreadableText(item));
  const more = unreadable.length - shownNames;
  return [...names, ...(more > 0 ? [`ほか ${more.toLocaleString()} 件`] : [])].join("\n");
}

function isIn(side: UnreadablePackage[], item: UnreadablePackage) {
  return side.some((other) => other.package === item.package);
}

// 前から読めないものは、このブランチの誤りではないので、後だけで読めないものと分ける。前と後の両方で読めないものは 1 件にする
export function unreadableGroups({ unreadable }: ChangesResponse) {
  const before = (unreadable ?? []).filter(({ end }) => end === "before");
  const after = (unreadable ?? []).filter(({ end }) => end === "after");
  return {
    both: after.filter((item) => isIn(before, item)),
    after: after.filter((item) => !isIn(before, item)),
    before: before.filter((item) => !isIn(after, item)),
  };
}

// 場所は、直す側の、後のコードのものにする
export function unreadableNotices(data: ChangesResponse) {
  const { both, after, before } = unreadableGroups(data);
  const fix = `影響を見落としているかもしれません。誤りを直して${data.worktree ? "調べ直す" : "コミットする"}と、結果に入ります`;
  return [
    { where: "変える前と後のどちらのコードでも", items: both, missed: fix },
    { where: "変えた後のコードで", items: after, missed: fix },
    { where: "変える前のコードで", items: before, missed: "消した関数とその影響を見落としているかもしれません" },
  ]
    .filter(({ items }) => items.length > 0)
    .map(
      ({ where, items, missed }) =>
        `${where}、読めなかったパッケージが ${items.length.toLocaleString()} 件あり、${missed}。\n${unreadableNames(items)}`,
    );
}
