// Package apitest checks that the C API qtshim/shim.h declares and the one
// internal/qt/load_linux.go binds are the same set of names.
//
// The binding is by string: purego looks each symbol up when the library is
// loaded, so a name that is misspelled, renamed or missing from the header does
// not fail the build. It fails when the Qt build starts, in a panic that names
// only the symbol - and only for the backend that has a Qt installation to run
// it on.
//
// This turns that into an ordinary test failure. It needs no toolkit, no cgo and
// no libnimbusqt.so, so it runs on every platform and in every build
// configuration, which is the point: the drift is caught where it is introduced,
// not on the one machine that can run Qt.
//
// It is a package of its own because internal/qt is behind `linux && qt`: a test
// in that package could not compile on Windows, and could not compile anywhere
// without the embedded library.
package apitest

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// call matches a function declaration or a call: an identifier followed by an
// opening parenthesis. Applied to the header with comments stripped, it finds
// every nimbus_ function the header promises.
var call = regexp.MustCompile(`\b(nimbus_[a-z0-9_]+)\s*\(`)

// bound matches the name string in a purego registration:
//
//	purego.RegisterLibFunc(&qtAbout, lib, "nimbus_qt_about")
//
// The second argument is always `lib` in this file; matching it keeps the
// pattern from picking up some other call that happens to take a string.
var bound = regexp.MustCompile(`RegisterLibFunc\(\s*&[A-Za-z0-9_]+\s*,\s*lib\s*,\s*"([A-Za-z0-9_]+)"\s*\)`)

func TestHeaderAndBindingsAgree(t *testing.T) {
	header := read(t, filepath.Join("..", "..", "..", "qtshim", "shim.h"))
	binding := read(t, filepath.Join("..", "load_linux.go"))

	declared := setOf(call.FindAllStringSubmatch(stripComments(header), -1))
	registered, duplicates := setAndDuplicates(bound.FindAllStringSubmatch(string(binding), -1))

	if len(declared) == 0 {
		t.Fatal("shim.h declares no nimbus_ functions; the test is looking at the wrong file")
	}
	if len(registered) == 0 {
		t.Fatal("load_linux.go registers no symbols; the test is looking at the wrong file")
	}

	for _, name := range sorted(missing(registered, declared)) {
		t.Errorf("load_linux.go binds %s, which shim.h does not declare", name)
	}
	for _, name := range sorted(missing(declared, registered)) {
		t.Errorf("shim.h declares %s, which load_linux.go does not bind", name)
	}
	for _, name := range sorted(duplicates) {
		t.Errorf("load_linux.go binds %s more than once", name)
	}
}

// stripComments removes // and /* */ comments so that a name mentioned in prose
// is not mistaken for a declaration. The header is heavily commented, and the
// comments name functions on purpose.
func stripComments(src []byte) string {
	lines := strings.Split(string(src), "\n")
	for i, line := range lines {
		if at := strings.Index(line, "//"); at >= 0 {
			lines[i] = line[:at]
		}
	}
	joined := strings.Join(lines, "\n")
	for {
		start := strings.Index(joined, "/*")
		if start < 0 {
			return joined
		}
		end := strings.Index(joined[start:], "*/")
		if end < 0 {
			return joined[:start]
		}
		joined = joined[:start] + joined[start+end+2:]
	}
}

func setOf(matches [][]string) map[string]bool {
	out := make(map[string]bool, len(matches))
	for _, m := range matches {
		out[m[1]] = true
	}
	return out
}

// setAndDuplicates is setOf plus the names that occurred more than once. A
// duplicate registration is always a copy-paste mistake: the second one silently
// replaces the first, so the function it was meant to bind stays nil and is
// called as a nil pointer at the worst possible moment.
func setAndDuplicates(matches [][]string) (map[string]bool, map[string]bool) {
	out := make(map[string]bool, len(matches))
	dupes := map[string]bool{}
	for _, m := range matches {
		if out[m[1]] {
			dupes[m[1]] = true
		}
		out[m[1]] = true
	}
	return out, dupes
}

func missing(a, b map[string]bool) map[string]bool {
	out := map[string]bool{}
	for name := range a {
		if !b[name] {
			out[name] = true
		}
	}
	return out
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}
