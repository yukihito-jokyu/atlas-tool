package domain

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
