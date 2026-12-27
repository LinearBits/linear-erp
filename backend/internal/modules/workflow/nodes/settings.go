package nodes

import "strings"

// Settings are what the author of a step chose for it, as far as that is known
// before it runs.
type Settings struct {
	Known map[string]string
	// Later are the settings a run fills in: one that a connection feeds, or a
	// text with {{ }} in it.
	Later map[string]bool
}

// Missing reports whether a setting is empty and no run fills it in.
func (s Settings) Missing(name string) bool {
	return !s.Later[name] && strings.TrimSpace(s.Known[name]) == ""
}

// UnfinishedChecker is implemented by a step that needs a setting only because
// of what else is chosen in it. Unfinished names the ones that are missing.
type UnfinishedChecker interface {
	Unfinished(settings Settings) []string
}
