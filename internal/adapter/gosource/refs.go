package gosource

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// pendingRef は、全部のパッケージを読み終えてから、定義がリポジトリの中かを決める Ref。
type pendingRef struct {
	file         string
	line, column int
	used         *token.File
	// at は、定義の名前の場所。テストなしとテスト込みのパッケージでは、同じ定義が別の types.Object と token.Pos になるので、
	// ファイルの名前とバイトの位置で同じ定義と見分ける。
	at   token.Position
	name string
}

// addRef は、src の ident が関数、メソッド、パッケージの直下の型を指していれば、覚えておく（MAP-11）。
func (c *collector) addRef(src source, ident *ast.Ident, obj types.Object, used *token.File) {
	switch obj := obj.(type) {
	case *types.Func:
	case *types.TypeName:
		if obj.Pkg() == nil || obj.Parent() != obj.Pkg().Scope() {
			return
		}

	default:
		return
	}

	pos := src.fset.PositionFor(ident.Pos(), false)
	c.refs = append(c.refs, pendingRef{
		file: src.file, line: pos.Line, column: pos.Column,
		used: used, at: src.fset.PositionFor(obj.Pos(), false), name: obj.Name(),
	})
}

// addRefs は、定義が解析したファイルにある Ref を、ファイルごとにまとめる。定義には、出てきた順に番号を振る。
func (c *collector) addRefs() {
	a := &c.analysis

	slices.SortFunc(c.refs, func(x, y pendingRef) int {
		return cmp.Or(cmp.Compare(x.file, y.file), cmp.Compare(x.line, y.line), cmp.Compare(x.column, y.column))
	})

	files := map[*token.File]string{}
	numbers := map[token.Position]int{}

	for _, ref := range c.refs {
		file, ok := files[ref.used]
		if !ok {
			file = c.definedIn(ref.used)
			files[ref.used] = file
		}

		if file == "" {
			continue
		}

		n, ok := numbers[ref.at]
		if !ok {
			n = len(a.Definitions)
			numbers[ref.at] = n
			a.Definitions = append(a.Definitions, c.definition(ref, file))
		}

		if len(a.Refs) == 0 || a.Refs[len(a.Refs)-1].File != ref.file {
			a.Refs = append(a.Refs, domain.FileRefs{File: ref.file})
		}

		last := &a.Refs[len(a.Refs)-1]
		last.Refs = append(last.Refs, domain.Ref{Line: ref.line, Column: ref.column, Definition: n})
	}

	c.refs = nil
}

// definedIn は、used が解析したファイルならそのパスを返す。cgo の写しは、行が元のファイルとずれるので空にする。
func (c *collector) definedIn(used *token.File) string {
	file, name := locate(used, c.files)
	if name != used.Name() {
		return ""
	}

	return file
}

func (c *collector) definition(ref pendingRef, file string) domain.Definition {
	def := domain.Definition{Name: ref.name, File: file, Line: ref.at.Line}
	if fn, ok := c.functions[ref.at]; ok {
		def.Line, def.Function = fn.StartLine, fn.FullName
	}

	return def
}
