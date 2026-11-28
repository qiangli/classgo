//go:build !unix

package fsperm

import "os"

// restrict changes nothing where Unix permission bits do not apply; see
// Apply.
func restrict(string, bool, os.FileMode) Result { return Result{} }
