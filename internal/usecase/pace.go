package usecase

import (
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// pace は、解析が終わるまでを見込むための時刻。began は、ファイルを読み始めた時刻、tracing は、つながりを調べ始めた時刻。
type pace struct {
	began, tracing time.Time
}

// advance は、now に from の段階から to の段階へ進んだことを覚える。
func (p *pace) advance(from, to domain.Stage, now time.Time) {
	// ほかの解析が終わるのを待った時間を、終わるまでの見込みに入れない
	if from == domain.StageWaiting {
		p.began = now
	}

	if to == domain.StageTraceCalls {
		p.tracing = now
	}
}
