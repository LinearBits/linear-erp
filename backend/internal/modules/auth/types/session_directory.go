package types

import "time"

const (
	SessionDirectoryActive  = "active"
	SessionDirectoryExpired = "expired"
	SessionDirectoryAll     = "all"
)

type SessionDirectoryRequest struct {
	Page   int    `json:"page"`
	Size   int    `json:"size"`
	Status string `json:"status"`
	Search string `json:"search"`
}

type SessionDirectoryItem struct {
	ID           string     `json:"id,omitempty"`
	OwnerID      string     `json:"owner_id,omitempty"`
	OwnerName    string     `json:"owner_name,omitempty"`
	OwnerEmail   string     `json:"owner_email,omitempty"`
	Active       bool       `json:"active"`
	IPAddress    string     `json:"ip_address,omitempty"`
	DeviceType   string     `json:"device_type,omitempty"`
	Browser      string     `json:"browser,omitempty"`
	OS           string     `json:"os,omitempty"`
	UserAgent    string     `json:"user_agent,omitempty"`
	LastActivity *time.Time `json:"last_activity,omitempty"`
}

type SessionDirectoryResponse struct {
	Items   []SessionDirectoryItem `json:"items"`
	Total   int64                  `json:"total"`
	Active  int64                  `json:"active"`
	Matched int64                  `json:"matched"`
	Page    int32                  `json:"page"`
	Size    int32                  `json:"size"`
}
