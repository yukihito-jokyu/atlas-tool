package usecase

import (
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	wholePercent = 100
	// almostDone は、見込んだ時刻を過ぎたときの残り時間。残り時間がわからないことを表す 0 と分ける。
	almostDone = time.Second
)

// ComparisonProgress は、変更の前と後のコードの解析を合わせた進み具合（DIF-16）。解析中でなければ空にする。
type ComparisonProgress struct {
	// Estimate の Percent は、2 つを合わせた割合。前と後はほとんど同じコードなので、同じ重さと見る。見積もれなければ 0 にする。
	// Remaining は、Last の解析が終わるまでの時間。見積もれなければ 0 にし、見込んだ時刻を過ぎたら almostDone にする。
	domain.Estimate

	// End は、解析している側。Last は、その後に解析する側がないこと。
	End   domain.ChangeEnd
	Last  bool
	Stage domain.Stage
}

// comparisonPace は、comparisonRun の今の解析の進み具合。u.mu を持って読み書きする。
type comparisonPace struct {
	pace

	end      domain.ChangeEnd
	progress domain.Progress
	// analyzed は、解析し終えた側の数。left は、今の側も含めて、まだ解析する側の数。
	analyzed, left int
}

// next は、end の側の解析を始める。left は、end も含めて、まだ解析する側の数。
func (p *comparisonPace) next(end domain.ChangeEnd, left int, now time.Time) {
	// つながりを調べずに終わったのは、go.mod のない側。一瞬で終わるので、半分終わったと数えない
	if !p.tracing.IsZero() {
		p.analyzed++
	}

	p.pace = pace{began: now}
	p.end, p.progress, p.left = end, domain.Progress{Stage: domain.StageReadFiles}, left
}

func (p *comparisonPace) shown(now time.Time) ComparisonProgress {
	current := p.progress.Estimate(p.began, p.tracing, now)
	found := ComparisonProgress{End: p.end, Last: p.left == 1, Stage: p.progress.Stage}

	// 見込みを大きく過ぎたら、終わった側の分だけに戻さず、割合を出さない
	if current.Percent == 0 && !p.tracing.IsZero() {
		return found
	}

	found.Percent = (p.analyzed*wholePercent + current.Percent) / (p.analyzed + p.left)

	// 後の側にかかる時間は、調べ始めるまで見込めない
	if found.Last && current.Percent > 0 {
		found.Remaining = max(current.Remaining, almostDone)
	}

	return found
}
