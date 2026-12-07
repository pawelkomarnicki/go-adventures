package adventure

import (
	"fmt"
	"net/http"
	"time"
)

// streamCampaignUpdates sends invalidation signals without including private campaign data.
// Each update and heartbeat rechecks access so a revoked spectator sees the stream close.
func (a *Application) streamCampaignUpdates(w http.ResponseWriter, r *http.Request) {
	events, unsubscribe := a.store.subscribeToCampaign(r.PathValue("id"))
	defer unsubscribe()
	if _, ok := a.loadCampaignPage(r, isSpectatorRequest(r)); !ok {
		http.NotFound(w, r)
		return
	}
	flush, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	rc := http.NewResponseController(w)
	for {
		if _, ok := a.loadCampaignPage(r, isSpectatorRequest(r)); !ok {
			_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := fmt.Fprint(w, "event: closed\ndata: 1\n\n"); err == nil {
				flush.Flush()
			}
			return
		}
		_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprint(w, "event: refresh\ndata: 1\n\n"); err != nil {
			return
		}
		flush.Flush()
		_ = rc.SetWriteDeadline(time.Time{})
		select {
		case <-r.Context().Done():
			return
		case <-events:
		case <-ticker.C:
		}
	}
}
