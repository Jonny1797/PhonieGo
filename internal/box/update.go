package box

import "github.com/Jonny1797/PhonieGo/internal/update"

// UpdateState is the part of the state about the box's software.
type UpdateState struct {
	// Available says whether this program can be updated: it is installed.
	Available bool `json:"available"`
	// Version is the running version and Previous the one to go back to.
	Version  string `json:"version"`
	Previous string `json:"previous"`
	// Operation is the running update or going back, and Result how the last
	// one ended. Both are null when there is none.
	Operation *update.Status `json:"operation"`
	Result    *update.Status `json:"result"`
}

// SetUpdateProgress puts where an update stands into the state. The idle time
// restarts when a run ends.
func (b *Box) SetUpdateProgress(p update.Progress) {
	if b.state.Update.Operation != nil && p.Operation == nil {
		b.Used()
	}
	b.state.Update.Previous, b.state.Update.Operation, b.state.Update.Result = p.Previous, p.Operation, p.Result
}

// Updating says whether an update or going back runs, started in the web UI or
// over SSH. Call from the event goroutine.
func (b *Box) Updating() bool {
	return b.state.Update.Operation != nil || b.cfg.UpdaterRunning != nil && b.cfg.UpdaterRunning()
}

// UpdateStarting claims the box for starting an update or going back, which is
// refused (false) during an upload. The returned function gives the claim up:
// from then on the running updater itself keeps uploads out.
func (b *Box) UpdateStarting() (done func(), ok bool) {
	b.Do(func() {
		if ok = b.uploads == 0; ok {
			b.startingUpdate = true
		}
	})
	return func() { b.Do(func() { b.startingUpdate = false }) }, ok
}
