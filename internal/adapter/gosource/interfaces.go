package gosource

import (
	"cmp"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// methodSets は、interface を、メソッドの名前のうち、その名前を持つ interface が最も少ないもので引く（HOT-08）。
// 型は、自分のメソッドの名前で引いた interface とだけ比べるので、同じ名前のメソッドを持つ interface が多くても遅くならない。
type methodSets map[string][]*types.Interface

// methodSetsOf は、pkgs と、その import の先のパッケージの直下で宣言した interface と、error を集める。
func methodSetsOf(pkgs []*packages.Package) methodSets {
	ifaces := interfacesOf(types.Universe.Lookup("error"))
	seen := map[*types.Package]bool{}

	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		if pkg.Types == nil || seen[pkg.Types] {
			return
		}

		seen[pkg.Types] = true

		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			ifaces = append(ifaces, interfacesOf(scope.Lookup(name))...)
		}
	})

	count := map[string]int{}

	for _, iface := range ifaces {
		for method := range iface.Methods() {
			count[method.Name()]++
		}
	}

	sets := methodSets{}

	for _, iface := range ifaces {
		key := ""

		for method := range iface.Methods() {
			name := method.Name()
			if key == "" || cmp.Or(cmp.Compare(count[name], count[key]), cmp.Compare(name, key)) < 0 {
				key = name
			}
		}

		sets[key] = append(sets[key], iface)
	}

	return sets
}

// interfacesOf は、obj が interface の型の名前なら、その interface を返す。エイリアスは、解いた先が interface なら返す。
// 型パラメーターのある型とエイリアスの interface は返さない。
func interfacesOf(obj types.Object) []*types.Interface {
	if _, ok := obj.(*types.TypeName); !ok {
		return nil
	}

	switch typ := obj.Type().(type) {
	case *types.Named:
		if typ.TypeParams().Len() > 0 {
			return nil
		}
	case *types.Alias:
		if typ.TypeParams().Len() > 0 {
			return nil
		}
	default:
		return nil
	}

	iface, ok := obj.Type().Underlying().(*types.Interface)
	if !ok || !iface.IsMethodSet() || iface.NumMethods() == 0 {
		return nil
	}

	return []*types.Interface{iface}
}

// satisfying は、pkgs で宣言した型と、型引数を決めた型が、s のどれかの interface を満たすために求められる
// メソッドの、宣言の場所を返す。埋め込んだ型から上がってきたメソッドは、埋め込み先の型に求められたものも入れる。
func (s methodSets) satisfying(pkgs []*packages.Package) map[token.Position]bool {
	found := map[token.Position]bool{}
	seen := map[types.Type]bool{}

	for _, pkg := range pkgs {
		check := func(typ types.Type) {
			if !seen[typ] {
				seen[typ] = true
				s.addSatisfying(pkg.Fset, typ, found)
			}
		}

		for _, obj := range pkg.TypesInfo.Defs {
			if obj, ok := obj.(*types.TypeName); ok {
				check(obj.Type())
			}
		}

		for _, instance := range pkg.TypesInfo.Instances {
			check(instance.Type)
		}
	}

	return found
}

// addSatisfying は、typ が満たす s の interface が求めるメソッドの、宣言の場所を found に入れる。
// ポインタのメソッドの集まりは、値のメソッドも含むので、ポインタで確かめる。
func (s methodSets) addSatisfying(fset *token.FileSet, typ types.Type, found map[token.Position]bool) {
	recv := receiverOf(typ)
	if recv == nil {
		return
	}

	ptr := types.NewPointer(recv)
	methods := types.NewMethodSet(ptr)

	for selection := range methods.Methods() {
		for _, iface := range s[selection.Obj().Name()] {
			if !types.Implements(ptr, iface) {
				continue
			}

			for method := range iface.Methods() {
				if fn, ok := methods.Lookup(method.Pkg(), method.Name()).Obj().(*types.Func); ok {
					found[fset.PositionFor(fn.Origin().Pos(), false)] = true
				}
			}
		}
	}
}

// receiverOf は、typ が名前のある interface でない型なら、メソッドを確かめる型を返す。ほかは nil を返す。
// 型引数を決めていない型は、メソッドのレシーバーの、型パラメーターのままの型にし、メソッドがなければ nil を返す。
// 埋め込んだ型から上がってくるメソッドは、型引数を決めた型で確かめる。
func receiverOf(typ types.Type) types.Type {
	named, ok := typ.(*types.Named)
	if !ok || types.IsInterface(named) {
		return nil
	}

	if named.TypeParams().Len() == 0 || named.TypeArgs().Len() > 0 {
		return named
	}

	if named.NumMethods() == 0 {
		return nil
	}

	recv := named.Method(0).Signature().Recv().Type()
	if ptr, ok := recv.(*types.Pointer); ok {
		return ptr.Elem()
	}

	return recv
}
