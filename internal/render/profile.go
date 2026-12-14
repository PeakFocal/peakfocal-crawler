// SPDX-License-Identifier: Apache-2.0

package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// profilePrefix starts the name of every throwaway browser profile, so a
// later run can find the ones a killed process left behind.
func profilePrefix() string { return brand.Binary + "-render-" }

// newProfileDir creates a throwaway profile directory named after this
// process: <binary>-render-<pid>-<random>.
func newProfileDir(tempDir string) (string, error) {
	dir, err := os.MkdirTemp(tempDir, profilePrefix()+strconv.Itoa(os.Getpid())+"-")
	if err != nil {
		return "", fmt.Errorf("browser profile: %w", err)
	}
	return dir, nil
}

// sweepStaleProfiles removes profile directories whose owning process no
// longer runs (a crawler killed with SIGKILL cannot clean up after
// itself), after killing any browser process still using one. It returns
// how many directories it removed.
func sweepStaleProfiles(tempDir string) int {
	if tempDir == "" {
		tempDir = os.TempDir()
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !strings.HasPrefix(name, profilePrefix()) {
			continue
		}
		pidText, _, ok := strings.Cut(strings.TrimPrefix(name, profilePrefix()), "-")
		pid, err := strconv.Atoi(pidText)
		if !ok || err != nil || pid == os.Getpid() || pidAlive(pid) {
			continue
		}
		dir := filepath.Join(tempDir, name)
		killProfileProcesses(dir)
		if os.RemoveAll(dir) == nil {
			n++
		}
	}
	return n
}
