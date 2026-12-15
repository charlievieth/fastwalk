//go:build windows

package fastwalk

import (
	"io/fs"
	"syscall"
)

// isJunction reports whether de is a directory junction, volume mount point
// or other non-symlink name surrogate reparse point to a directory.
//
// Since Go 1.23, os.Lstat and os.ReadDir report these as ModeIrregular
// instead of ModeSymlink (GODEBUG winsymlink=1, the default for any main
// module that declares go 1.23 or newer). Go only hides the directory bit of
// name surrogate reparse points, so an irregular entry that Windows still
// reports as a directory is one of them.
func isJunction(de fs.DirEntry) bool {
	if de.Type() != fs.ModeIrregular {
		return false
	}
	fi, err := de.Info()
	if err != nil {
		return false
	}
	d, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return false
	}
	const mask = syscall.FILE_ATTRIBUTE_DIRECTORY | syscall.FILE_ATTRIBUTE_REPARSE_POINT
	return d.FileAttributes&mask == mask
}
