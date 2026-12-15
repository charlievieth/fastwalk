//go:build windows

package fastwalk_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/charlievieth/fastwalk"
)

// mklinkJunction creates an NTFS directory junction at link that points to
// target. Unlike symlinks, junctions do not require any special privileges.
func mklinkJunction(t *testing.T, target, link string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Skipf("skipping: unable to create junction: %v: %s", err, out)
	}
}

// createJunctionTree creates the following tree in a temporary directory and
// returns its path:
//
//	src/bar/bar.go
//	src/bar/junction -> src/foo
//	src/foo/foo.go
//	src/foo/loop     -> src
func createJunctionTree(t *testing.T) string {
	t.Helper()
	// Since Go 1.23, os.Lstat and os.ReadDir report directory junctions
	// (mount points) as ModeIrregular instead of ModeSymlink. This is the
	// default for any main module that declares go 1.23 or newer, so make
	// sure that the tests exercise it regardless of fastwalk's go.mod.
	t.Setenv("GODEBUG", strings.TrimPrefix(os.Getenv("GODEBUG")+",winsymlink=1", ","))

	tempdir := t.TempDir()
	if err := writeFile(filepath.Join(tempdir, "src", "foo", "foo.go"), "one", 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(tempdir, "src", "bar", "bar.go"), "two", 0644); err != nil {
		t.Fatal(err)
	}
	mklinkJunction(t, filepath.Join(tempdir, "src", "foo"), filepath.Join(tempdir, "src", "bar", "junction"))
	mklinkJunction(t, filepath.Join(tempdir, "src"), filepath.Join(tempdir, "src", "foo", "loop"))
	return tempdir
}

// walkJunctions walks root and returns the sorted paths passed to walkFn,
// relative to root. If wrap is not nil it is applied to walkFn.
func walkJunctions(t *testing.T, conf *fastwalk.Config, root string, wrap func(fs.WalkDirFunc) fs.WalkDirFunc, onEntry func(fs.DirEntry) error) []string {
	t.Helper()
	var (
		mu  sync.Mutex
		got []string
	)
	walkFn := func(path string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mu.Lock()
		got = append(got, strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(root)))
		n := len(got)
		mu.Unlock()
		if n > 100 {
			return fmt.Errorf("junction loop: walked %d entries", n)
		}
		if onEntry != nil {
			return onEntry(de)
		}
		return nil
	}
	if wrap != nil {
		walkFn = wrap(walkFn)
	}
	if err := fastwalk.Walk(conf, root, walkFn); err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	return got
}

func checkJunctionWalk(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("walk mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestFastWalk_Follow_Junction(t *testing.T) {
	root := createJunctionTree(t)
	got := walkJunctions(t, &fastwalk.Config{Follow: true}, root, nil, nil)
	checkJunctionWalk(t, got, []string{
		"",
		"/src",
		"/src/bar",
		"/src/bar/bar.go",
		"/src/bar/junction",
		"/src/bar/junction/foo.go",
		"/src/bar/junction/loop",
		"/src/foo",
		"/src/foo/foo.go",
		"/src/foo/loop",
	})
}

func TestFastWalk_NoFollow_Junction(t *testing.T) {
	root := createJunctionTree(t)
	got := walkJunctions(t, &fastwalk.Config{Follow: false}, root, nil, nil)
	checkJunctionWalk(t, got, []string{
		"",
		"/src",
		"/src/bar",
		"/src/bar/bar.go",
		"/src/bar/junction",
		"/src/foo",
		"/src/foo/foo.go",
		"/src/foo/loop",
	})
}

func TestFastWalk_TraverseLink_Junction(t *testing.T) {
	root := createJunctionTree(t)
	got := walkJunctions(t, &fastwalk.Config{Follow: false}, root, nil, func(de fs.DirEntry) error {
		if de.Name() == "junction" {
			return fastwalk.ErrTraverseLink
		}
		return nil
	})
	checkJunctionWalk(t, got, []string{
		"",
		"/src",
		"/src/bar",
		"/src/bar/bar.go",
		"/src/bar/junction",
		"/src/bar/junction/foo.go",
		"/src/bar/junction/loop",
		"/src/foo",
		"/src/foo/foo.go",
		"/src/foo/loop",
	})
}

// Walk src/bar so that the junction targets are outside of the root and are
// only reached through the junctions.

func TestIgnoreDuplicateDirs_Junction(t *testing.T) {
	root := filepath.Join(createJunctionTree(t), "src", "bar")
	got := walkJunctions(t, nil, root, fastwalk.IgnoreDuplicateDirs, nil)
	// The callback is called for "loop/bar" and "loop/foo", but they are
	// not traversed since both were already visited.
	checkJunctionWalk(t, got, []string{
		"",
		"/bar.go",
		"/junction",
		"/junction/foo.go",
		"/junction/loop",
		"/junction/loop/bar",
		"/junction/loop/foo",
	})
}

func TestIgnoreDuplicateFiles_Junction(t *testing.T) {
	root := filepath.Join(createJunctionTree(t), "src", "bar")
	got := walkJunctions(t, nil, root, fastwalk.IgnoreDuplicateFiles, nil)
	checkJunctionWalk(t, got, []string{
		"",
		"/bar.go",
		"/junction",
		"/junction/foo.go",
		"/junction/loop",
	})
}
