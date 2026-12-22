package domain

import "time"

// ChurnPeriod は、変更回数を数える期間（HOT-03）。
type ChurnPeriod string

// 選べる期間。
const (
	Churn30Days ChurnPeriod = "30d"
	Churn90Days ChurnPeriod = "90d"
	Churn1Year  ChurnPeriod = "1y"
)

// Since は、now から期間の分だけ前の時刻を返す。知らない期間なら now を返し、何も数えないようにする。
func (p ChurnPeriod) Since(now time.Time) time.Time {
	switch p {
	case Churn30Days:
		return now.AddDate(0, 0, -30)
	case Churn90Days:
		return now.AddDate(0, 0, -90)
	case Churn1Year:
		return now.AddDate(-1, 0, 0)
	default:
		return now
	}
}
