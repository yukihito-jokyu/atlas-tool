package domain

import "testing"

// ANA-17。ほかの指定が当たるフォルダの中を指す指定は、解析する範囲を変えないので、あってもなくても同じ範囲とする。
func TestScopeEqualIgnoresFoldersInsideOtherSkippedFolders(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		saved, now  []string
		sameFolders bool
	}{
		{"place under a name", []string{"vendor/", "vendor/x/"}, []string{"vendor/"}, true},
		{"place under a name in the middle", []string{"x/"}, []string{"x/", "vendor/x/"}, true},
		{"place under a place", []string{"/gen/", "gen/sub/"}, []string{"/gen/"}, true},
		{"place of a name at the root", []string{"gen/", "/gen/"}, []string{"gen/"}, true},
		{"the outer folder removed", []string{"vendor/", "vendor/x/"}, []string{"vendor/x/"}, false},
		{"place is not a name", []string{"vendor/x/"}, []string{"vendor/"}, false},
		{"root place is not a name", []string{"/gen/"}, []string{"gen/"}, false},
		{"folder that shares a prefix", []string{"a/b/"}, []string{"a/b/", "a/bc/d/"}, false},
		{"name that shares a prefix", []string{"x/"}, []string{"x/", "a/xy/"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			saved, now := Scope{Skip: c.saved}, Scope{Skip: c.now}
			if got := saved.Equal(now); got != c.sameFolders {
				t.Errorf("Scope%v.Equal(Scope%v) = %v, want %v", c.saved, c.now, got, c.sameFolders)
			}

			if got := now.Equal(saved); got != c.sameFolders {
				t.Errorf("Scope%v.Equal(Scope%v) = %v, want %v", c.now, c.saved, got, c.sameFolders)
			}
		})
	}
}
