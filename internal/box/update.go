package box

// UpdateState is the part of the state about the box's software.
type UpdateState struct {
	// Available says whether this program can be updated: it is installed.
	Available bool `json:"available"`
	// Version is the running version and Previous the one to go back to.
	Version  string `json:"version"`
	Previous string `json:"previous"`
	// Operation is the running update or going back, and Result how the last
	// one ended. Both are null when there is none.
	Operation any `json:"operation"`
	Result    any `json:"result"`
}
