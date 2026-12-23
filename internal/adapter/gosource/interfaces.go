package gosource

import (
	"go/types"

	"golang.org/x/tools/go/packages"
)

// methodSets は、メソッドの名前ごとの、そのメソッドを持つ interface。
type methodSets map[string][]*types.Interface

// methodSetsOf は、pkgs と、その import の先のパッケージの直下で宣言した interface と、error を集める（HOT-08）。
func methodSetsOf(pkgs []*packages.Package) methodSets {
	sets := methodSets{}
	sets.add(types.Universe.Lookup("error"))

	seen := map[*types.Package]bool{}

	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		if pkg.Types == nil || seen[pkg.Types] {
			return
		}

		seen[pkg.Types] = true

		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			if obj, ok := scope.Lookup(name).(*types.TypeName); ok {
				sets.add(obj)
			}
		}
	})

	return sets
}

// add は、obj が interface なら、そのメソッドを覚える。名前のない interface と、型パラメーターのある interface は入れない。
func (s methodSets) add(obj types.Object) {
	named, ok := obj.Type().(*types.Named)
	if !ok || named.TypeParams().Len() > 0 {
		return
	}

	iface, ok := named.Underlying().(*types.Interface)
	if !ok || !iface.IsMethodSet() {
		return
	}

	for method := range iface.Methods() {
		s[method.Name()] = append(s[method.Name()], iface)
	}
}

// satisfies は、fn が、型に s のどれかの interface を満たさせるメソッドかを返す。
// ポインタのメソッドの集まりは、値のメソッドも含むので、ポインタで確かめる。
func (s methodSets) satisfies(fn *types.Func) bool {
	recv := fn.Signature().Recv()
	if recv == nil {
		return false
	}

	typ := recv.Type()
	if _, ok := typ.(*types.Pointer); !ok {
		typ = types.NewPointer(typ)
	}

	for _, iface := range s[fn.Name()] {
		if types.Implements(typ, iface) {
			return true
		}
	}

	return false
}
