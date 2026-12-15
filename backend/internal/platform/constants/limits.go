// Package constants provides named constants for limits and thresholds used across the backend.
package constants

// List and pagination limits.
const (
	// DefaultListSize is the default page size when none is specified.
	DefaultListSize = 50
	// MaxListSize is the maximum allowed page/list size to prevent excessive load.
	MaxListSize = 500
	// DefaultSearchLimit is the default limit for search results.
	DefaultSearchLimit = 50
	// MaxSearchLimit is the maximum allowed search result limit.
	MaxSearchLimit = 500
)
