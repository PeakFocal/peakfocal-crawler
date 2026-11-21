// SPDX-License-Identifier: Apache-2.0

//go:build !unix && !windows

package store

import "os"

// lockFile is a no-op where the OS offers no advisory lock (js, wasip1,
// plan9); none of these is a release target.
func lockFile(*os.File) error { return nil }
