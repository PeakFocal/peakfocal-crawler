// SPDX-License-Identifier: Apache-2.0

package llm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// KeyLookup finds an API key: first in an environment variable, then in
// the OS keychain (handoff section 12: keys come from the environment or
// the keychain and never enter a crawl file). The keychain is read with
// the operating system's own command-line tool, so the build stays free
// of cgo:
//
//   - Linux and the BSDs: secret-tool (libsecret), item attributes
//     service=<Service> account=<account>;
//   - macOS: security find-generic-password -s <Service> -a <account> -w;
//   - Windows: environment variable only (the Credential Manager has no
//     built-in command that prints a stored secret).
type KeyLookup struct {
	// Service is the keychain service name the key is stored under.
	Service string
	// Getenv reads an environment variable; nil uses os.Getenv.
	Getenv func(string) string
	// Run runs a keychain command and returns its standard output; nil
	// runs the command. Tests replace it.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// GOOS selects the keychain tool; empty uses runtime.GOOS.
	GOOS string
	// Timeout bounds the keychain command; default 5 s.
	Timeout time.Duration
}

// Key sources.
const (
	SourceEnvironment = "environment"
	SourceKeychain    = "keychain"
)

// Find returns the key from envVar or, when that is empty, from the
// keychain item for account, and where it came from. A missing key is
// ErrNoKey; a keychain tool that is not installed counts as missing.
func (k KeyLookup) Find(ctx context.Context, envVar, account string) (Secret, string, error) {
	getenv := k.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if v := strings.TrimSpace(getenv(envVar)); v != "" {
		return NewSecret(v), SourceEnvironment, nil
	}
	name, args := k.command(account)
	if name == "" {
		return Secret{}, "", fmt.Errorf("%w: set %s (this platform reads keys from the environment only)", ErrNoKey, envVar)
	}
	run := k.Run
	if run == nil {
		run = runCommand
	}
	timeout := k.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := run(cctx, name, args...)
	if err != nil {
		if ctx.Err() != nil {
			return Secret{}, "", fmt.Errorf("keychain lookup: %w", ctx.Err())
		}
		// The tool's error output is not passed on: it is of no use to
		// the operator and could quote what it read.
		return Secret{}, "", fmt.Errorf("%w: set %s or store the key in the keychain (%s)", ErrNoKey, envVar, k.hint(account))
	}
	s := NewSecret(string(out))
	if s.Empty() {
		return Secret{}, "", fmt.Errorf("%w: set %s or store the key in the keychain (%s)", ErrNoKey, envVar, k.hint(account))
	}
	return s, SourceKeychain, nil
}

func (k KeyLookup) goos() string {
	if k.GOOS != "" {
		return k.GOOS
	}
	return runtime.GOOS
}

// command returns the keychain command for this platform, or "" when
// there is none.
func (k KeyLookup) command(account string) (string, []string) {
	if k.Service == "" || account == "" {
		return "", nil
	}
	switch k.goos() {
	case "darwin":
		return "security", []string{"find-generic-password", "-s", k.Service, "-a", account, "-w"}
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly":
		return "secret-tool", []string{"lookup", "service", k.Service, "account", account}
	}
	return "", nil
}

// hint tells the operator how to store the key.
func (k KeyLookup) hint(account string) string {
	switch k.goos() {
	case "darwin":
		return "security add-generic-password -s " + k.Service + " -a " + account + " -w"
	default:
		return "secret-tool store --label=" + k.Service + " service " + k.Service + " account " + account
	}
}

var errNoTool = errors.New("keychain tool not found")

func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, errNoTool
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // fixed tool names and arguments
	cmd.Stdin = nil
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}
