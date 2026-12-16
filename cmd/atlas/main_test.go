package main

import "testing"

func TestBrokenOnPurpose(t *testing.T) {
	t.Parallel()
	t.Fatal("broken on purpose")
}
