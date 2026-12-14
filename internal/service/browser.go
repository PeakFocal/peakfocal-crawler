// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"errors"
	"fmt"
	"runtime"

	"github.com/PeakFocal/peakfocal-crawler/internal/render"
)

// EnvNoSandbox, when "1", runs the browser without its sandbox (CI as
// root only); EnvBrowser names a browser binary. Interfaces read them.
const (
	EnvNoSandbox = render.EnvNoSandbox
	EnvBrowser   = render.EnvBrowser
)

// provisioner returns the browser provisioner of this service.
func (l *Local) provisioner() (render.Provisioner, error) {
	dir := l.opts.BrowserCacheDir
	if dir == "" {
		d, err := render.DefaultCacheDir()
		if err != nil {
			return render.Provisioner{}, err
		}
		dir = d
	}
	return render.Provisioner{System: render.HostSystem(runtime.GOOS), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
		CacheDir: dir, Endpoint: l.opts.BrowserEndpoint, Client: l.opts.BrowserClient}, nil
}

func browserInfo(b render.Browser) BrowserInfo {
	return BrowserInfo{Path: b.Path, Version: b.Version, Source: BrowserSource(b.Source), Note: b.Note}
}

// DetectBrowser implements Browsers: provisioning steps 1 to 3 (the
// configured path, then installed browsers, then the managed one),
// without downloading anything. Finding none is not an error: the result
// has source "none" and a note saying what to do.
func (l *Local) DetectBrowser(ctx context.Context) (BrowserInfo, error) {
	p, err := l.provisioner()
	if err != nil {
		return BrowserInfo{}, err
	}
	b, err := p.Detect(ctx, l.opts.Defaults().Render.BrowserPath)
	if err != nil && !errors.Is(err, render.ErrNoBrowser) {
		return BrowserInfo{}, fmt.Errorf("detect browser: %w", err)
	}
	if err != nil && b.Note == "" {
		b.Note = err.Error()
	}
	return browserInfo(b), nil
}

// InstallBrowser implements Browsers: step 4, a download of
// chrome-headless-shell from Chrome for Testing, only with consent.
func (l *Local) InstallBrowser(ctx context.Context, req InstallRequest) (BrowserInfo, error) {
	if !req.Consent {
		return BrowserInfo{Source: BrowserNone}, fmt.Errorf("install browser: %w", ErrConsent)
	}
	p, err := l.provisioner()
	if err != nil {
		return BrowserInfo{}, err
	}
	var progress func(done, total int64)
	if req.Progress != nil {
		progress = func(done, total int64) {
			if total < 0 {
				total = -1
			}
			req.Progress(Progress{Stage: "download", Done: done, Total: total})
		}
	}
	b, err := p.Install(ctx, render.InstallOptions{Consent: true, Progress: progress})
	if err != nil {
		info := browserInfo(b)
		if errors.Is(err, render.ErrNoBuild) {
			return info, fmt.Errorf("install browser: %w: %w", ErrInvalid, err)
		}
		return info, fmt.Errorf("install browser: %w", err)
	}
	return browserInfo(b), nil
}

// RemoveBrowser implements Browsers: it deletes the managed browser only.
func (l *Local) RemoveBrowser(ctx context.Context) error {
	p, err := l.provisioner()
	if err != nil {
		return err
	}
	return p.Remove(ctx)
}
