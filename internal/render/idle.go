// SPDX-License-Identifier: Apache-2.0

package render

import "time"

// idleWaiter implements the wait after the load event (handoff section
// 8): the page is settled once at most MaxIdleRequests requests have been
// in flight for idle, or once waitCap has passed since load.
type idleWaiter struct {
	idle, waitCap time.Duration
	quietSince    time.Time
}

// settled reports whether waiting is over at now, given the load time and
// the requests in flight, and whether it ended because of the cap.
func (w *idleWaiter) settled(now, loadAt time.Time, inflight int) (done, capped bool) {
	if inflight > MaxIdleRequests {
		w.quietSince = time.Time{}
	} else if w.quietSince.IsZero() {
		w.quietSince = now
	}
	if !w.quietSince.IsZero() && now.Sub(w.quietSince) >= w.idle {
		return true, false
	}
	if now.Sub(loadAt) >= w.waitCap {
		return true, true
	}
	return false, false
}
