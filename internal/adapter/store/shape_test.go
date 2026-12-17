package store

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

var writeShape = flag.Bool("write-shape", false, "write testdata/shape_v<Version>.txt")

// gob は、型のフィールドが変わっても、エラーにせずに読んでしまう。
// 保存する型を変えたら、版を上げないとこのテストが落ちるようにする。
func TestSavedShapeChangesOnlyWithVersion(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	writeType(&b, reflect.TypeFor[[]domain.Project](), 0, map[reflect.Type]bool{})
	writeType(&b, reflect.TypeFor[domain.Analysis](), 0, map[reflect.Type]bool{})

	path := filepath.Join("testdata", fmt.Sprintf("shape_v%d.txt", Version))
	if *writeShape {
		if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: raise Version if the saved types changed, then run go test -write-shape", err)
	}

	if b.String() != string(want) {
		t.Errorf("saved types differ from %s. Raise Version, then run go test -write-shape", path)
	}
}

func writeType(b *strings.Builder, typ reflect.Type, depth int, seen map[reflect.Type]bool) {
	indent := strings.Repeat("  ", depth)

	switch typ.Kind() {
	case reflect.Slice:
		b.WriteString("[]")
		writeType(b, typ.Elem(), depth, seen)
	case reflect.Struct:
		b.WriteString(typ.Name())

		if seen[typ] {
			b.WriteString("\n")

			return
		}

		seen[typ] = true

		b.WriteString(" {\n")

		for field := range typ.Fields() {
			fmt.Fprintf(b, "%s  %s ", indent, field.Name)
			writeType(b, field.Type, depth+1, seen)
		}

		fmt.Fprintf(b, "%s}\n", indent)

	default:
		fmt.Fprintf(b, "%s\n", typ.Kind())
	}
}
