package wire

import "time"

// ProviderKey reports one online metadata source's key without revealing it (ADR-0132).
type ProviderKey struct {
	Provider string `json:"provider" enum:"hardcover,google_books,goodreads"`
	// State is unreadable when a key is stored but cannot be decrypted with the server's current secret key.
	State     string     `json:"state" enum:"unset,set,unreadable" doc:"unreadable: stored under a different LITARA_SECRET_KEY; enter it again."`
	Hint      string     `json:"hint,omitempty" maxLength:"16" doc:"A masked form of the key, such as abcd...wxyz. Never the key itself."`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

type ProviderKeyList struct {
	Items []ProviderKey `json:"items" maxItems:"10"`
}

// SetProviderKey replaces a source's key. The key is write-only: no response ever contains it.
type SetProviderKey struct {
	Key string `json:"key" minLength:"1" maxLength:"4096"`
}
