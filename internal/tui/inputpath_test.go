package tui

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/svanichkin/ysync/internal/profile"
)

func makeInputDir(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func checkInputPath(t *testing.T, raw, dir string) {
	t.Helper()
	want, err := profile.Canonical(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := inputPath(raw)
	if err != nil || got != want {
		t.Errorf("inputPath(%q) = %q, %v; want %q", raw, got, err, want)
	}
}

func TestInputPath(t *testing.T) {
	// The literal %20 in the name fails if a URI is decoded twice.
	dir := makeInputDir(t, t.TempDir(), "My Folder %20")
	slashed := "/" + strings.TrimPrefix(filepath.ToSlash(dir), "/")
	uri := (&url.URL{Scheme: "file", Path: slashed}).String()

	for name, raw := range map[string]string{
		"literal":       dir,
		"line ending":   dir + "\r\n",
		"spaces around": "  " + dir + " ",
		"double quotes": `"` + dir + `"`,
		"single quotes": "'" + dir + "' ",
		"file URI":      uri,
		"localhost URI": strings.Replace(uri, "file://", "file://localhost", 1),
		"quoted URI":    `"` + uri + `"`,
	} {
		t.Run(name, func(t *testing.T) { checkInputPath(t, raw, dir) })
	}
}

func TestInputPathEscaped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("backslash is a separator")
	}
	root := t.TempDir()

	dropped := makeInputDir(t, root, "It's (a) $HOME & b")
	checkInputPath(t, root+`/It\'s\ \(a\)\ \$HOME\ \&\ b `, dropped)

	makeInputDir(t, root, "end")
	trailing := makeInputDir(t, root, "end ")
	checkInputPath(t, root+`/end\  `, trailing)

	makeInputDir(t, root, "x y")
	literal := makeInputDir(t, root, `x\ y`)
	checkInputPath(t, root+`/x\ y`, literal)
}

func TestInputPathRejects(t *testing.T) {
	root := t.TempDir()
	makeInputDir(t, root, "dir")
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YSYNC_TEST_DIR", root)

	for _, raw := range []string{
		"", " \n", `""`,
		file,
		filepath.Join(root, "missing"),
		filepath.Join(root, "d*"),
		"$YSYNC_TEST_DIR",
		"file://server/share",
		"file:///bad%zz",
	} {
		if got, err := inputPath(raw); err == nil {
			t.Errorf("inputPath(%q) = %q; want error", raw, got)
		}
	}
}

func TestInputCandidatesWindows(t *testing.T) {
	for raw, want := range map[string]string{
		`C:\My Folder\new`:           `C:\My Folder\new`,
		`"C:\My Folder\new\"`:        `C:\My Folder\new\`,
		`\\server\share\dir`:         `\\server\share\dir`,
		"file:///C:/My%20Folder/new": "C:/My Folder/new",
	} {
		got, err := inputCandidates(raw, true)
		if err != nil || len(got) == 0 || got[len(got)-1] != want {
			t.Errorf("inputCandidates(%q) = %q, %v; want last %q", raw, got, err, want)
		}
	}
}
