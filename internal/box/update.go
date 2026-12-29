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

// SetUpdateProgress puts where an update stands into the state.
func (b *Box) SetUpdateProgress(p update.Progress) {
	b.state.Update.Previous, b.state.Update.Operation, b.state.Update.Result = p.Previous, p.Operation, p.Result
}

// Updating says whether an update or going back runs, started in the web UI or
// over SSH.
func (b *Box) Updating() bool { return b.state.Update.Operation != nil }
