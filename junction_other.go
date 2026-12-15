//go:build !windows

package fastwalk

import "io/fs"

func isJunction(fs.DirEntry) bool { return false }
