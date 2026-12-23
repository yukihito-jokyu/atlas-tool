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

var writeShape = flag.Bool("write-shape", false, "write testdata/shape_*.txt")

// gob は、型のフィールドが変わっても、エラーにせずに読んでしまう。
// 保存する型を変えたら、版を上げないとこのテストが落ちるようにする。
func TestSavedShapeChangesOnlyWithVersion(t *testing.T) {
	t.Parallel()

	shapes := []struct {
		name    string
		version uint32
		typ     reflect.Type
	}{
		{"projects", ProjectsVersion, reflect.TypeFor[[]domain.Project]()},
		{"analysis", AnalysisVersion, reflect.TypeFor[domain.Analysis]()},
		{"instance", InstanceVersion, reflect.TypeFor[instanceRecord]()},
		{"marks", MarksVersion, reflect.TypeFor[[]domain.Mark]()},
		{"read", ReadVersion, reflect.TypeFor[[]string]()},
		{"order", TourOrderVersion, reflect.TypeFor[domain.TourOrder]()},
	}
	for _, shape := range shapes {
		var b strings.Builder
		writeType(&b, shape.typ, 0, map[reflect.Type]bool{})

		path := filepath.Join("testdata", fmt.Sprintf("shape_%s_v%d.txt", shape.name, shape.version))
		if *writeShape {
			if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v: raise the version if the saved types changed, then run go test -write-shape", err)
		}

		if b.String() != string(want) {
			t.Errorf("saved types differ from %s. Raise the version, then run go test -write-shape", path)
		}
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
