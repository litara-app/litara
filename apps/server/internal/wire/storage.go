package wire

import "github.com/google/uuid"

// StorageReport is whether the server can write to each folder it writes to (ADR-0165), checked on each read.
type StorageReport struct {
	Problems int            `json:"problems" doc:"How many checks are not ok. The web app warns administrators when this is above zero"`
	Checks   []StorageCheck `json:"checks"`
}

// StorageCheck is one folder the server writes to.
type StorageCheck struct {
	Kind      string     `json:"kind" enum:"cache,temp,book_drop,library" doc:"What the folder is for"`
	Label     string     `json:"label" doc:"A short name for the folder, such as Cache or the library's name"`
	Path      string     `json:"path,omitempty" doc:"The folder checked; absent when none could be chosen"`
	State     string     `json:"state" enum:"ok,fallback,not_writable,missing,unavailable" doc:"ok: writable. fallback: the configured folder cannot be used and another is. not_writable, missing, unavailable: writes there fail"`
	Message   string     `json:"message" doc:"What the state means and what to change"`
	LibraryID *uuid.UUID `json:"libraryId,omitempty" doc:"With kind library, the library"`
}
