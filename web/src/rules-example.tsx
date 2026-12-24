// 画面案 Fin-RulesEmpty（RUL-07）。atlas.yml がないときに、解析結果のフォルダから作った例を出し、写せるようにする
import { CopyButton } from "./copy-button";

export function RulesExample({ example }: { example: string }) {
  // 例は atlas が LF で書き、最後の行も改行で終える
  const lines = example.replace(/\n$/u, "").split("\n");
  // 層に入れるパッケージがないとき、atlas は layers を書かず、has-test のルールだけの例を作る
  const hasTestOnly = lines[0] !== "layers:";
  return (
    <section className="rules-example" aria-labelledby="rules-example-title">
      <h2 id="rules-example-title">atlas.yml がありません</h2>
      <p>
        リポジトリの一番上に atlas.yml
        を置くと、層の順番や、使ってはいけない依存を確かめられます。下は、このリポジトリのフォルダから作った例です。置いたら、この画面を開き直してください。
      </p>
      {hasTestOnly && (
        <p>
          層に分けられるパッケージがないので、例はテストの有無を確かめるルールだけです。テストのないパッケージは、置くと違反に出ます。テストを解析しない設定では、確かめません。
        </p>
      )}
      <ol className="rules-lines" aria-label="atlas.yml の例">
        {lines.map((text, i) => (
          // 同じ中身の行（空の行など）もあるので、順番で見分ける
          // oxlint-disable-next-line react/no-array-index-key
          <li key={i}>
            <span className="rules-line-number" aria-hidden="true">
              {i + 1}
            </span>
            <code>{text}</code>
          </li>
        ))}
      </ol>
      <div className="rules-example-actions">
        <CopyButton label="例を写す" what="atlas.yml の例" textOf={() => example} />
      </div>
    </section>
  );
}
