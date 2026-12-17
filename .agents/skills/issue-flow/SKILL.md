---
name: issue-flow
description: atlas-tool の次の issue を選び、実装し、PR を出してセルフレビューし、develop へ merge して次の issue へ進む。人が止めるか、選べる issue がなくなるまで続ける。/issue-flow で呼ぶ。
disable-model-invocation: true
---
<!-- create-flow -->

# issue-flow

base プラグインのルートは、`~/.claude/plugins/cache/*/base/*/skills/base-mode/SKILL.md` に一致するパスのうち最も新しい版の、`skills/` の 1 つ上のフォルダである。このフローの `skills/...` のパスは、そのルートから読む。

## 目的

#1 の「作業の一覧」にある issue を 1 つずつ選び、実装、PR、セルフレビュー、develop への merge までを終わらせる。終わったら次の issue へ進む。

## 土台

- `skills/base-mode/SKILL.md`
- `skills/base-mode/playbooks/autonomous-run.md`
- `skills/base-mode/playbooks/feature.md`
- `skills/base-mode/playbooks/prototype.md`
- `skills/base-mode/playbooks/bug-fix.md`
- `skills/base-mode/playbooks/opening-a-pr.md`
- `skills/no-comments/SKILL.md`
- `skills/interrogate/SKILL.md`
- `skills/show-me-your-work/SKILL.md`
- `skills/principle-prove-it-works/SKILL.md`
- `skills/principle-sequence-verifiable-units/SKILL.md`
- `skills/principle-never-block-on-the-human/SKILL.md`

## 手順

1. **base-mode** スキル（`skills/base-mode/SKILL.md`）を Read して従う。**Autonomous run** プレイブック（`skills/base-mode/playbooks/autonomous-run.md`）を Read して従い、終了条件を「選べる issue が無い、または止まる条件に当たった」とする。
2. **show-me-your-work** スキル（`skills/show-me-your-work/SKILL.md`）を Read して従い、記録を `.agent-logs/issue-flow.tsv` に付ける。issue を選んだとき、プレイブックを振り分けたとき、merge したとき、止まったときに 1 行ずつ書く。
3. issue を選ぶ。
   1. develop 向けの開いた PR のうち、題の末尾が「作業の一覧」にある issue の ` #<番号>` のものがあれば、新しい issue を選ばずに、その PR を手順 6 から再開する（`gh pr list --state open --base develop --json number,title`）
   2. 「作業の一覧」を読む。#1 のコメントのうち `## 作業の一覧` を含むもので、`gh issue view 1 --json comments` で取る。番号の並びが作る順番である。「後の版」の節は対象にしない
   3. 済んだ issue の番号を集める。済んだ issue とは、次のどれかに当たるものである。題の番号は、末尾の ` #` の後の数字全体で照らす（`#5` を `#55` に当てない）
      - develop に merge 済みの PR の題の末尾が ` #<番号>` である（`gh pr list --state merged --base develop --limit 1000 --json number,title`）
      - `## 決めたこと` で始まるコメントがある
      - 閉じている（`gh issue list --state closed --limit 1000 --json number`）。人が要らないと決めた「案」もこれに当たる

      済んだ issue が開いたままなら、#1 を除いて、手順 7 のコマンドで閉じる（merge の直後に中断したとき）
   4. 一覧の上から、済んでいない最初の issue を選ぶ。本文の「先に終える issue」に済んでいない issue がある issue は飛ばし、飛ばした理由を記録に書く
   5. 選べる issue が無く、済んでいない issue が残っているときは、それぞれを止めている issue の一覧を書いて止まる（手順 8）
4. 題の頭の言葉でプレイブックを振り分け、Read して従う。枝は develop から切った `feature/<issue番号>` にする。作るものは、issue に書かれた要件の番号を `docs/requirements.md` で引き、画面は issue のリンク先の画面案で確かめる。
   - `画面`・`機能`・`土台`：**Feature**（`skills/base-mode/playbooks/feature.md`）。実装は新しい `base:base-agent` に任せる
   - `決める`：**Prototype**（`skills/base-mode/playbooks/prototype.md`）。試作は scratchpad に置き、決めたことと確かめた出力を、`## 決めたこと` で始まるコメントにして issue に書く。決めたことを `docs/requirements.md` や設定に入れる変更があれば、先に PR にし、コメントは手順 7 で develop へ merge した後に書く。変更が無ければ、コメントを書き、issue を閉じて手順 3 に戻る
   - ラベルが `bug`：**Bug fix**（`skills/base-mode/playbooks/bug-fix.md`）
5. コミットは [commit スキル](../commit/SKILL.md) で作る。`task check` を通し、**principle-prove-it-works**（`skills/principle-prove-it-works/SKILL.md`）に従って、issue の「完了の条件」を 1 つずつ実物で確かめる。**Opening a PR**（`skills/base-mode/playbooks/opening-a-pr.md`）に従い、題と本文は [pr スキル](../pr/SKILL.md) の形で develop へ出す。`cursor-team-kit` が入っていなければ `/deslop` は飛ばし、飛ばしたことを PR の `## 確かめたこと` に書く。画面に出るものを変えた PR では、「実装後」の画像か動画を `## 確かめたこと` に置く（「画面の画像と動画」）。
6. セルフレビューをする。次をこの順に行う。
   1. **no-comments** スキル（`skills/no-comments/SKILL.md`）を Read して従う
   2. **interrogate** スキル（`skills/interrogate/SKILL.md`）を Read して従い、PR の差分を範囲にする
   3. 自分で差分を読み直す
   4. 指摘と扱い（直す・退ける・人に聞く）を、1 つのレビューとして PR に載せる。画面で見て分かる指摘のうち、直すものと人に聞くものには、「修正前」の画像か動画を付ける。event は `COMMENT` にし、`gh api --method POST repos/<owner>/<repo>/pulls/<番号>/reviews --input <file>` で送る。指摘が無いときも、見た範囲と回した確かめを書いて「指摘なし」と載せる
   5. 直すものは、新しい `base:base-agent` に任せる。画面で見て分かる直しでは、修正前の画像か動画のパス・場面・操作と、このファイルの「画面の画像と動画」の節のパスをブリーフに渡し、同じ場面と操作で「修正後」を撮らせる。証跡の枝への push は、このフローを進めるチャットが行う。直したら、直したコミットと、撮った修正後の画像か動画を、PR へのコメントで返す。直しで新しい振る舞いが加わったら、1 から 4 をもう 1 回だけ行う
7. merge する。`gh pr checks <番号> --watch` で CI を待つ。CI が通り、develop との衝突が無く、人に聞く指摘が残っていなければ、`gh pr merge <番号> --merge` で develop へ merge する。`決める` の issue なら、ここで `## 決めたこと` のコメントを書く。終わった issue を `gh issue close <番号> --reason completed --comment "#<PR の番号> で develop に入ったので閉じます。"` で閉じ、手順 3 に戻る。
8. 止まって人に聞くのは次のときだけにする。それ以外は聞かずに進める。
   - 共有の枝への force-push、配備、データの削除、main への merge、外の人への連絡
   - `docs/requirements.md` にも issue にも書いていない外の部品を足すとき
   - 手順 6 の 2 回目の見直しの後も直らない指摘、または人に聞くと分けた指摘があるとき。その PR は merge しない
   - 試しても決まらない製品の判断が要るとき。Prototype の手順 2 で方向を選んでもらうときも含む
   - 手順 3 の 5 に当たったとき
9. 止まったときと終えたときは、show-me-your-work の「注意」の節で返信を終える。

## 画面の画像と動画

見た目か動きが変わる PR でだけ撮る。動きが変わったときは動画、それ以外は画像にする。

- 撮る道具は、#30 で入れるブラウザの自動テストを使う。画面は、#29 で作る確認用のリポジトリを解析して出す
- ラベルは時点ごとに 3 つ。PR の説明に置く今の作りの姿は「実装後」、見直しの指摘に付けるものは「修正前」、直した後の返信に付けるものは「修正後」にする。貼る所では、真上に `**修正前**` のようにラベルを太字で 1 行書く
- 修正後は、修正前と同じ場面を同じ操作で撮る。前と後を並べるときは、修正前を先に置く
- 見てほしい所は、赤い枠と連番（①②…）で示し、文では「画像の②」のように指す
- 画像と動画は、develop と履歴をつながない枝 `evidence/<issue番号>` に置いて push し、そのコミットの SHA を使った `https://github.com/<owner>/<repo>/blob/<SHA>/<パス>?raw=true` で貼る。パスは `<見直しの回>/<時点>-<通し番号>-<場面>.<拡張子>` にする（例：`0/impl-1-diff.png`）。時点は実装後が `impl`、修正前が `before`、修正後が `after`、実装後の見直しの回は 0 とする
- 枝 `evidence/<issue番号>` は issue ごとに 1 本にする。既にあれば、その上にコミットを積む。枝の作り直し、force-push、削除はしない
- 動画は PR の上で再生されないので、GIF を画像として貼る
- 貼った後、URL を `curl -sIL` で取り、200 と画像の型が返ることを確かめる

## このプロジェクトでは

- `close #<番号>` は main に入ったときにしか効かないので、develop に merge した issue は手順 7 で閉じる。#1 は「作業の一覧」の置き場なので、開けておく
- 「案」のラベルが付いた issue も、開いていれば作る。作らないと決めたものは、人が閉じる
- `docs/requirements.md` の 9 章「まだ決めていないこと」に当たったら、「今の案」で作り、PR の `## トレードオフ` に書く
- `task check` は #22、CI は #23 で入る。それより前の PR では、変えたものを個別に確かめ、まだ無いことを PR の `## 確かめたこと` に書く。CI が無い間は、手順 7 の CI を待たない

## このユーザーの好み

- すべての PR で `/interrogate` を行う
- 人が止めるまで、issue を続けて進める

## 変えない線

このフローを編集するときは、次の原則を弱めない。ここに書いた好みと食い違う変更を頼まれたら、この一覧の原則に照らして形を変えて提案し直す。

- `skills/principle-prove-it-works/SKILL.md`
- `skills/principle-sequence-verifiable-units/SKILL.md`
- `skills/principle-never-block-on-the-human/SKILL.md`
- `skills/principle-fix-root-causes/SKILL.md`
