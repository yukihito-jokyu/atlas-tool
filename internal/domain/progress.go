package domain

import "time"

// Stage は、解析の段階。ANA-11 の順に進む。
type Stage int

const (
	// StageWaiting は、ほかのプロジェクトの解析が終わるのを待っていること。
	StageWaiting Stage = iota
	// StageReadFiles は、Go のファイルを読み、型を調べていること。
	StageReadFiles
	// StageFindFunctions は、関数、型、import を取り出していること。
	StageFindFunctions
	// StageTraceCalls は、呼び出しと入口を調べていること。
	StageTraceCalls
	// StageMatchTests は、テストが送るリクエストを入口に対応づけていること。
	StageMatchTests
)

// Progress は、解析の進み具合。数は、終わった段階のものだけを入れ、終わっていない段階のものは 0 にする。
type Progress struct {
	Stage Stage
	// Files は、読んだ Go のファイルの数。
	Files int
	// Functions は、見つけた関数とメソッドの数。
	Functions int
	// Calls は、見つけた呼び出しの数。
	Calls int
}

// つながりを調べる時間は、依存先の分の 2 秒ほどに、関数の数の 1 次と 2 次の項を足して見込む。関数が 12 万の
// リポジトリでは、6 万のときの 4 倍かかった。値は 2026 年 12 月に計ったもの（docs/requirements.md の ANA-19 の段落）。
const (
	traceBase        = 2 * time.Second
	tracePerFunction = 100 * time.Microsecond
	// 関数の数の 2 乗 1 つあたりのナノ秒。
	traceSquaredNanos = 5
	wholePercent      = 100
)

// Estimate は、解析が終わるまでの見込み。見積もれないうちは空にする。
type Estimate struct {
	// Percent は、終わった割合。見積もれたら 1 から 99 のどれか。
	Percent int
	// Remaining は、終わるまでの残り時間。見込んだ時刻を過ぎたら 0 にする。
	Remaining time.Duration
}

// Estimate は、began にファイルを読み始め、tracing につながりを調べ始めた解析の、now での見込みを返す。
// ファイルを読む時間は、go のビルドのキャッシュの有無で何倍も変わり、途中の進みも数えられないので、つながりを調べ始めるまでは見積もらない。
// 終わる時刻は、調べ始めたときの関数の数で決めて動かさないので、残り時間は増えない。見込んだ時間の倍を過ぎたら、見積もらない。
func (p Progress) Estimate(began, tracing, now time.Time) Estimate {
	if p.Stage < StageTraceCalls || began.IsZero() || tracing.IsZero() {
		return Estimate{}
	}

	expected := traceBase + time.Duration(p.Functions)*tracePerFunction +
		time.Duration(p.Functions*p.Functions*traceSquaredNanos)

	// 依存先が大きいと、見込みの何倍もかかる。いつまでも「もうすぐ」と出さず、見積もれないものとする
	if now.Sub(tracing) > 2*expected {
		return Estimate{}
	}

	end := tracing.Add(expected)
	percent := int(wholePercent * now.Sub(began) / end.Sub(began))

	return Estimate{Percent: min(max(percent, 1), wholePercent-1), Remaining: max(end.Sub(now), 0)}
}
