package web

import (
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// testCommand は、dir で tests を流す、sh、bash、zsh に貼ってそのまま動くコマンドを返す（DIF-12）。tests がなければ空にする。
// 画面からは端末のフォルダがわからないので、先に dir へ移る。
func testCommand(dir string, tests []domain.Function, outside []string) string {
	run := testRun(tests, outside)
	if run == "" {
		return ""
	}

	return "cd " + shellQuote(dir) + " && " + run
}

// testRun は、プロジェクトのフォルダで tests を流すコマンドを返す。tests がなければ空にする。
// go.mod がプロジェクトの下のフォルダにあることも、モジュールが複数あることもあるので、パッケージごとに go -C でそのフォルダへ移って流す。
// パッケージごとに -run を分け、別のパッケージの同じ名前のテストを流さない。
// outside は、効く go.work の use にないモジュールのパッケージのフォルダで、go が go.work のせいで始める前に止まるので、GOWORK=off で流す。
func testRun(tests []domain.Function, outside []string) string {
	if len(tests) == 0 {
		return ""
	}

	names := map[string][]string{}

	for _, test := range tests {
		folder := path.Dir(test.File)
		names[folder] = append(names[folder], test.Name)
	}

	commands := make([]string, 0, len(names))

	for _, folder := range slices.Sorted(maps.Keys(names)) {
		run := slices.Compact(slices.Sorted(slices.Values(names[folder])))

		pattern := "^" + run[0] + "$"
		if len(run) > 1 {
			pattern = "^(" + strings.Join(run, "|") + ")$"
		}

		command := "go test -run " + shellQuote(pattern)
		if folder != "." {
			command = "go -C " + shellQuote(folder) + " test -run " + shellQuote(pattern)
		}

		if slices.Contains(outside, folder) {
			command = "GOWORK=off " + command
		}

		commands = append(commands, command)
	}

	return strings.Join(commands, " && ")
}

// testFolders は、tests があるパッケージのフォルダを、重ねずに返す。
func testFolders(tests []domain.Function) []string {
	folders := make([]string, 0, len(tests))
	for _, test := range tests {
		folders = append(folders, path.Dir(test.File))
	}

	slices.Sort(folders)

	return slices.Compact(folders)
}

// shellQuote は、s を、sh で 1 つの語として読める形にする。記号のない語は、読みやすいようにそのまま返す。
func shellQuote(s string) string {
	isPlain := s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		isWord := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'

		return !isWord && !strings.ContainsRune("_./-+,:@", r)
	})
	if isPlain {
		return s
	}

	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
