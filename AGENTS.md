# AGENTS.md

atlas-tool で作業する人と AI のルール。`CLAUDE.md` はこのファイルを読み込むだけにする。

atlas-tool は、Go のリポジトリを解析し、ここを直すとどこに影響するかを、コードと図で確かめるツール。要件の正本は [docs/requirements.md](docs/requirements.md)。根拠が「案」の要件は、まだ合意していない提案である。「案」の issue も、開いていれば作る。作らないと決めたものは、人が閉じる。

## 作業の進め方

- 作業は issue ごとに進める。順番は、[issue #1 のコメント「作業の一覧」](https://github.com/yukihito-jokyu/atlas-tool/issues/1#issuecomment-7768984626)の上から。「後の版」の節は、今は作らない
- 枝は `develop` から切り、名前を `feature/<issue番号>` にする
- PR の向き先は `develop`
- `main` に入れるのは、人が確かめて承認してから
- 完了を報告する前に `task check` を通す。PR を出すと CI でも動く
- `develop` に merge したら、その issue を `gh issue close` で閉じる。`close #<issue番号>` は、`main` に入ったときにしか効かない

戻せる作業（issue、枝、コミット、push、PR の作成など）は、聞かずに進めて、確かめた結果を見せる。止まって人に聞くのは、次のとき。

- 共有の枝への force-push
- 配備
- データの削除
- `main` への merge
- 外の人への連絡
- 要件定義書にも issue にも書いていない外の部品を足すとき

## コマンド

道具の版は Nix で固定している。`task` と `lefthook` は、開発環境の中で実行する。

| 目的 | コマンド |
| --- | --- |
| 開発環境に入る | `nix develop` |
| フォルダに入ると開発環境に入るようにする（最初に一度） | `direnv allow` |
| コミット前の検査を有効にする（最初に一度） | `lefthook install` |
| 整形、lint、テスト、画面のビルドをまとめて確かめる | `task check` |
| 画面の動きをブラウザのテストだけで確かめる（`task check` にも入っている。どちらも、`atlas` を動かしていたら止めてから流す） | `task web:e2e` |
| 整形する | `task fmt` |
| 画面の型を Go の型から作り直す（API の応答の型を変えたら流し、出力もコミットする） | `task web:types` |
| 画面を作り直す（`web/` を変えたら流し、出力もコミットする） | `task web:build` |

## フォルダと依存の向き

依存の向きは `main.go → adapter → usecase → domain` の一方向にする。これは逆向きの import を禁じる決まりで、層を飛ばす import はしてよい。`main.go` は usecase、domain、infra を、adapter は domain を直接 import してよい。

フォルダは、入れる中身ができたときに作る。次の表には、まだ作っていないフォルダもある。

| フォルダ | 置くもの | 依存の決まり |
| --- | --- | --- |
| `cmd/atlas/` | `main.go` | usecase の生成と、adapter をつなぐ処理は、ここにだけ書く |
| `internal/domain/` | 保存のしかたと通信を知らないコード | 標準ライブラリと domain だけを使う。ただし `database/sql`、`net/http` は使わない |
| `internal/usecase/` | 保存と通信を interface 経由で行うコード | 標準ライブラリ、domain、usecase だけを使う。ただし `database/sql`、`net/http` は使わない |
| `internal/adapter/<相手>/` | 相手ごとの adapter | 相手ごとに 1 つのパッケージにし、中で分けない。ほかの adapter と infra に依存しない |
| `internal/infra/<道具>/` | 技術的な土台 | domain、usecase、adapter に依存しない |
| `web/` | 画面（React、TypeScript、Vite）。`task web:build` の出力は `internal/adapter/web/dist/` に入り、Go のバイナリに埋め込まれる | - |
| `testdata/sample/` | 解析と画面のテストが使う、画面案の例と同じ形の Go のリポジトリ。期待する import、関数、型、呼び出し、入口、テストの有無、影響の範囲は `expected.json` に書く。コードの行番号は画面案と合わせてあるので、ずらさない。整形は `gofmt` だけで行う | - |

依存の向きと細かい書き方は lint で検査する。決まりは [.golangci.yml](.golangci.yml) にある。

## 記録

- 記録は `log/slog` で、標準エラー出力に出す。出してよいのは、入口の `cmd/atlas/main.go` と `internal/adapter/web/` だけ。ほかの場所では、エラーを `%w` で包んで返す
- 記録とエラーの文に、解析したコードの中身を入れない。ファイルの場所、行、名前は入れてよい
- API が 500 番台を返すときは、理由を記録にだけ出し、応答には入れない

## スキル

正本は `.agents/skills/` に置く。`.claude/skills` はそこへのリンク。

- 次の issue を続けて進める：[issue-flow](.agents/skills/issue-flow/SKILL.md)（`/issue-flow`）
- コミットする：[commit](.agents/skills/commit/SKILL.md)
- PR を出す：[pr](.agents/skills/pr/SKILL.md)
- 日本語の文章を書く、直す：[japanese-writing](.agents/skills/japanese-writing/SKILL.md)
