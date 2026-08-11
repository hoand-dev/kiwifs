package storage

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// IgnoreFileName is read from the storage root, if present, to extend the
// built-in ignore list.
const IgnoreFileName = ".kiwiignore"

// defaultIgnoreNames are always skipped when listing a directory.
//
// node_modules is here because internal/watcher already skips it
// (watcher.go: skipDirName) while List did not — so a directory the watcher
// refused to watch still got walked and indexed by the search indexer. The
// index then kept those entries forever, because the watcher that would have
// removed them never looked there in the first place. Same list on both
// sides removes the asymmetry.
var defaultIgnoreNames = []string{"node_modules"}

// ignoreSet decides whether a single directory entry should be skipped.
//
// Patterns match against ONE path segment (a file or directory name), never
// against a whole relative path. That is deliberate: List only ever sees the
// entries of one directory, so a name test is all it can answer cheaply, and
// it is enough for the cases that matter (node_modules, bin, obj, certs).
// Consequences worth knowing:
//
//   - "build" ignores every directory named build at any depth, not just the
//     one at the root. Anchoring with a leading "/" is accepted but the
//     anchor is dropped.
//   - Negation ("!keep-me") is NOT supported. Such lines are skipped, so a
//     pattern cannot be re-included once matched.
//   - "*.tmp" works, because the glob is applied to the segment.
type ignoreSet struct {
	patterns []string
}

// loadIgnoreSet builds the ignore set for a root: the built-in defaults plus
// whatever <root>/.kiwiignore lists. A missing or unreadable ignore file is
// not an error — the defaults still apply.
func loadIgnoreSet(root string) *ignoreSet {
	s := &ignoreSet{patterns: append([]string(nil), defaultIgnoreNames...)}

	f, err := os.Open(filepath.Join(root, IgnoreFileName))
	if err != nil {
		return s
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "!") {
			continue // negation unsupported — see type comment
		}
		// Accept gitignore-ish decoration but reduce to a bare segment name:
		// "/build/" and "build" mean the same thing here.
		line = strings.Trim(line, "/")
		if line == "" || strings.Contains(line, "/") {
			// A multi-segment pattern can never match a single name; keeping
			// it would silently do nothing, so drop it rather than pretend.
			continue
		}
		s.patterns = append(s.patterns, line)
	}
	return s
}

// match reports whether a directory entry name is ignored.
func (s *ignoreSet) match(name string) bool {
	if s == nil {
		return false
	}
	for _, p := range s.patterns {
		if p == name {
			return true
		}
		if strings.ContainsAny(p, "*?[") {
			if ok, err := filepath.Match(p, name); err == nil && ok {
				return true
			}
		}
	}
	return false
}
