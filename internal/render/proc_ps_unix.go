// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package render

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// guardDirEnv carries the profile directory to the guard process. It is
// passed in the environment, not as an argument, so the guard does not
// show up in a process listing under the profile's name.
const guardDirEnv = brand.EnvPrefix + "RENDER_GUARD_DIR"

// guardScript is run by /bin/sh as the guard. It blocks reading file
// descriptor 3, a pipe whose write end only the crawler holds, so it
// wakes up when the crawler closes the pipe or dies for any reason,
// SIGKILL included. It then kills every process started with
// --user-data-dir=<profile>, the browser and its helpers. The script
// only names the flag, never the directory, so it cannot match itself.
const guardScript = `cat <&3 >/dev/null 2>&1
m="--user-data-dir=$` + guardDirEnv + `"
ps -axww -o pid=,command= | while read -r pid cmd; do
  case "$cmd" in
    "$m"|"$m "*|*" $m"|*" $m "*) kill -9 "$pid" 2>/dev/null ;;
  esac
done
`

// startGuard starts a process that kills the browser using profile dir
// when this process ends without calling the returned stop, and also
// when stop is called (a no-op then, as the browser is gone). It exists
// because Chrome on macOS does not exit when its DevTools pipe closes:
// its tabs go, the main process and its helpers stay (doc.go).
//
// The guard runs in its own session, so a terminal's Ctrl-C or hang-up
// does not reach it, and holds nothing but the read end of the pipe.
func startGuard(dir string) (stop func(), err error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("browser guard: %w", err)
	}
	cmd := exec.CommandContext(context.Background(), "/bin/sh", "-c", guardScript)
	cmd.Env = append(os.Environ(), guardDirEnv+"="+dir)
	cmd.ExtraFiles = []*os.File{r} // descriptor 3 in the guard
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = r.Close()
		_ = w.Close()
		return nil, fmt.Errorf("browser guard: %w", err)
	}
	_ = r.Close()
	go func() { _ = cmd.Wait() }() // reap it; it ends right after the write end closes
	var once sync.Once
	return func() { once.Do(func() { _ = w.Close() }) }, nil
}

// profileProcesses lists the live (not zombie) processes, other than this
// one, started with --user-data-dir=dir.
func profileProcesses(dir string) ([]int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-axww", "-o", "pid=,stat=,command=").Output()
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	want := "--user-data-dir=" + dir
	var pids []int
	for line := range strings.SplitSeq(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[1], "Z") {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil || pid == os.Getpid() {
			continue
		}
		// The command is what follows the pid and the state columns.
		_, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		_, rest, _ = strings.Cut(strings.TrimLeft(rest, " "), " ")
		if hasArg(strings.TrimLeft(rest, " "), want) {
			pids = append(pids, pid)
		}
	}
	return pids, nil
}

// hasArg reports whether arg appears in the command line as a whole
// space-separated word, so one profile's name that begins another's does
// not match it.
func hasArg(cmd, arg string) bool {
	for i := 0; ; {
		j := strings.Index(cmd[i:], arg)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(arg)
		if (start == 0 || cmd[start-1] == ' ') && (end == len(cmd) || cmd[end] == ' ') {
			return true
		}
		i = start + 1
	}
}

// killProfileProcessesPS kills the processes started with
// --user-data-dir=dir (a browser that outlived its crawler, and its
// helpers) by listing processes with ps, until a few passes find none.
func killProfileProcessesPS(dir string) {
	deadline := time.Now().Add(2 * time.Second)
	for quiet := 0; quiet < 3 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		pids, err := profileProcesses(dir)
		if err != nil {
			return
		}
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		if len(pids) == 0 {
			quiet++
		} else {
			quiet = 0
		}
	}
}
