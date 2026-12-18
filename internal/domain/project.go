package domain

import "errors"

// ErrOutdatedAnalysis は、保存した解析結果の形が今の版と違い、解析し直しが要ることを表す。
var ErrOutdatedAnalysis = errors.New("saved analysis is outdated")

// Project は、解析するリポジトリ。
type Project struct {
	// ID は、プロジェクトを見分ける名前。解析結果は、この名前で保存する。
	ID string
	// Dir は、リポジトリのフォルダ。
	Dir string
	// URL は、GitHub から取得したリポジトリの URL。端末のフォルダを指定して追加したときは空にする。
	URL string
	// Skip は、解析しないフォルダ。書き方は gosource.Load の skip と同じ。
	Skip []string
}
