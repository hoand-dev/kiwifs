package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestListSkipsIgnored is the regression guard for the bug this patch fixes:
// List walked into node_modules, so the search indexer read every vendored
// .md file even though internal/watcher refused to watch them.
func TestListSkipsIgnored(t *testing.T) {
	root := t.TempDir()

	mustWrite := func(rel string) {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("# x\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("docs/real.md")
	mustWrite("node_modules/pkg/README.md")        // built-in default
	mustWrite("apps/web/node_modules/dep/READ.md") // nested, must also go
	mustWrite("apps/api/bin/out.md")               // from .kiwiignore
	mustWrite("certs/note.md")                     // from .kiwiignore
	mustWrite("scratch/x.tmp.md")                  // NOT matched: glob is per segment
	mustWrite("keep/x.md")

	ignoreFile := filepath.Join(root, IgnoreFileName)
	body := "# comment\n\n/bin/\ncerts\n!keep\nsome/nested/path\n"
	if err := os.WriteFile(ignoreFile, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}

	l, err := NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	if err := Walk(context.Background(), l, "/", func(e Entry) error {
		got = append(got, e.Path)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{
		"docs/real.md":     true,
		"scratch/x.tmp.md": true,
		"keep/x.md":        true,
	}
	if len(got) != len(want) {
		t.Fatalf("walked %d files %v, want %d %v", len(got), got, len(want), want)
	}
	for _, p := range got {
		if !want[p] {
			t.Errorf("unexpected indexed path %q", p)
		}
	}

	// "!keep" must not re-include anything nor accidentally ignore "keep".
	if l.ignore.match("keep") {
		t.Error(`"keep" was ignored: the "!" line was parsed as a pattern`)
	}
	// A multi-segment pattern can never match a name, so it must be dropped
	// rather than stored where it would silently never fire.
	for _, p := range l.ignore.patterns {
		if p == "some/nested/path" {
			t.Error("multi-segment pattern was kept in the ignore set")
		}
	}
}

func TestIgnoreGlobMatchesSegment(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, IgnoreFileName),
		[]byte("*.bak\nobj\n"), 0644); err != nil {
		t.Fatal(err)
	}
	l, err := NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"notes.bak":    true,
		"obj":          true,
		"node_modules": true, // default still applies with a file present
		"notes.md":     false,
		"objects":      false, // exact match only, no prefix matching
	} {
		if got := l.ignore.match(name); got != want {
			t.Errorf("match(%q) = %v, want %v", name, got, want)
		}
	}
}
