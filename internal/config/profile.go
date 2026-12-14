// SPDX-License-Identifier: Apache-2.0

package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/PeakFocal/peakfocal-crawler/internal/brand"
)

// ProfileExt is the file extension of saved profiles.
const ProfileExt = ".toml"

// ErrProfileName is returned for names outside [a-z0-9_-], 1 to 64 chars.
var ErrProfileName = errors.New("profile names use a-z, 0-9, - and _, 1 to 64 characters")

var profileNameRE = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// Decode reads a TOML profile on top of Default. Unknown keys are errors,
// so a typo never silently falls back to a default. The result passes
// ValidateProfile.
func Decode(r io.Reader) (CrawlConfig, error) {
	c := Default()
	dec := toml.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		var sm *toml.StrictMissingError
		if errors.As(err, &sm) {
			return CrawlConfig{}, fmt.Errorf("%w: %s", ErrInvalid, strings.TrimSpace(sm.String()))
		}
		return CrawlConfig{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := c.ValidateProfile(); err != nil {
		return CrawlConfig{}, err
	}
	return c, nil
}

// Encode writes the persisted form of c as TOML.
func Encode(w io.Writer, c CrawlConfig) error {
	b, err := toml.Marshal(c.Persisted())
	if err != nil {
		return fmt.Errorf("encode profile: %w", err)
	}
	if _, err := w.Write(b); err != nil {
		return fmt.Errorf("write profile: %w", err)
	}
	return nil
}

// LoadFile reads a profile file.
func LoadFile(ctx context.Context, path string) (CrawlConfig, error) {
	if err := ctx.Err(); err != nil {
		return CrawlConfig{}, fmt.Errorf("load profile: %w", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return CrawlConfig{}, fmt.Errorf("load profile: %w", err)
	}
	c, err := Decode(bytes.NewReader(b))
	if err != nil {
		return CrawlConfig{}, fmt.Errorf("load profile %s: %w", path, err)
	}
	return c, nil
}

// SaveFile writes a profile atomically (temporary file, then rename) with
// owner-only permissions.
func SaveFile(ctx context.Context, path string, c CrawlConfig) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	if err := c.ValidateProfile(); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := Encode(&buf, c); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".profile-*")
	if err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("save profile: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	return nil
}

// DefaultProfileDir is <user config dir>/<binary>/profiles.
func DefaultProfileDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("profile directory: %w", err)
	}
	return filepath.Join(d, brand.Binary, "profiles"), nil
}

// DefaultDataDir is where the MCP server keeps crawl files unless the
// operator names another directory: <user config dir>/<binary>/crawls.
func DefaultDataDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("data directory: %w", err)
	}
	return filepath.Join(d, brand.Binary, "crawls"), nil
}

// Profiles is a directory of named profiles.
type Profiles struct {
	Dir string
}

func (p Profiles) path(name string) (string, error) {
	if !profileNameRE.MatchString(name) {
		return "", fmt.Errorf("%q: %w", name, ErrProfileName)
	}
	return filepath.Join(p.Dir, name+ProfileExt), nil
}

// List returns the profile names, sorted.
func (p Profiles) List(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	entries, err := os.ReadDir(p.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	names := []string{}
	for _, e := range entries {
		if n, ok := strings.CutSuffix(e.Name(), ProfileExt); ok && !e.IsDir() && profileNameRE.MatchString(n) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names, nil
}

// Load reads a named profile.
func (p Profiles) Load(ctx context.Context, name string) (CrawlConfig, error) {
	if err := ctx.Err(); err != nil {
		return CrawlConfig{}, fmt.Errorf("load profile: %w", err)
	}
	path, err := p.path(name)
	if err != nil {
		return CrawlConfig{}, err
	}
	return LoadFile(ctx, path)
}

// Save writes a named profile.
func (p Profiles) Save(ctx context.Context, name string, c CrawlConfig) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save profile: %w", err)
	}
	path, err := p.path(name)
	if err != nil {
		return err
	}
	return SaveFile(ctx, path, c)
}

// Delete removes a named profile.
func (p Profiles) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	path, err := p.path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	return nil
}
