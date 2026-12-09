package main

import "testing"

func TestOpenWithRefusesAnythingButAnOpenerAndAnAbsolutePath(t *testing.T) {
	for _, tc := range []struct{ program, path string }{
		{"sh", "/x"},
		{"open", "x.txt"},
		{"xdg-open", "-a"},
		{"open", ""},
	} {
		err := openWith(t.Context(), tc.program, tc.path)
		if err == nil {
			t.Errorf("openWith(%q, %q) = nil; want an error", tc.program, tc.path)
		}
	}
}
