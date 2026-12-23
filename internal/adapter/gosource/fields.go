package gosource

import (
	"cmp"
	"go/token"
	"go/types"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// pendingField は、全部のパッケージを読み終えてから、宣言がリポジトリの中かを決めるフィールド。
type pendingField struct {
	name  string
	used  *token.File
	files map[string]bool
}

// addFieldUse は、file に、field の名前を書いたことを覚えておく（HOT-08）。
// 同じフィールドは、テストなしとテスト込みのパッケージで別の types.Var になるので、宣言の場所で見分ける。
func (c *collector) addFieldUse(src source, field *types.Var, used *token.File) {
	at := src.fset.PositionFor(field.Pos(), false)

	pending, ok := c.fields[at]
	if !ok {
		pending = &pendingField{name: field.Name(), used: used, files: map[string]bool{}}
		c.fields[at] = pending
	}

	pending.files[src.file] = true
}

// addFields は、宣言が解析したファイルにあり、別のファイルで名前を書いたフィールドを、宣言の順に並べる。
func (c *collector) addFields() {
	for at, pending := range c.fields {
		file := c.definedIn(pending.used)
		if file == "" {
			continue
		}

		delete(pending.files, file)

		if len(pending.files) == 0 {
			continue
		}

		users := make([]string, 0, len(pending.files))
		for user := range pending.files {
			users = append(users, user)
		}

		slices.Sort(users)

		c.analysis.Fields = append(c.analysis.Fields, domain.Field{
			Name: pending.name, File: file, Line: at.Line, Users: users,
		})
	}

	slices.SortFunc(c.analysis.Fields, func(x, y domain.Field) int {
		return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Name, y.Name))
	})
}
