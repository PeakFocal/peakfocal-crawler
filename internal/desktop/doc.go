// SPDX-License-Identifier: Apache-2.0

// Package desktop holds the services the desktop app binds into its
// webview (handoff section 11, Phase 5). They wrap internal/service and
// nothing below it: no crawl, query or analysis logic lives here, only the
// shaping of requests and results for the user interface, the throttled
// events the interface listens to, and the app's own small state file
// (recent crawls and the active profile, kept in the user's configuration
// directory; nothing is sent anywhere).
//
// Only the files behind the "desktop" build tag import Wails (ADR 0008):
// they adapt App to the Wails event bus and lifecycle. Everything else
// builds and is tested with CGO_ENABLED=0 against a fake service.
//
//go:generate go run ./brandgen ../../frontend/src/generated/brand.ts ../../LICENSE ../../frontend/src/generated/licence.ts
package desktop
