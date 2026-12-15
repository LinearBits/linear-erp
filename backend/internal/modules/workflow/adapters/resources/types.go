package resources

import "time"

// Secret is a named encrypted value as returned to clients. It has no member
// for the value: a secret is write-only over the API.
type Secret struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
