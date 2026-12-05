package wire

// LibraryConfig is the per-library ingestion configuration (ADR-0050/0054/0058/0059).
// Backups default off (ADR-0051/0057); symlinks default excluded (ADR-0059).
type LibraryConfig struct {
	Mode               string   `json:"mode" enum:"index,managed"`
	RootPath           string   `json:"rootPath" minLength:"1" maxLength:"4096"`
	FollowSymlinks     bool     `json:"followSymlinks"`
	SentinelPath       *string  `json:"sentinelPath,omitempty" maxLength:"1024" doc:"Operator-supplied root identity file, relative to the root; never created automatically."`
	SentinelSHA256     *string  `json:"sentinelSha256,omitempty" pattern:"^[0-9a-f]{64}$"`
	ScanIntervalSecs   int      `json:"scanIntervalSecs,omitempty" minimum:"60" default:"900"`
	VerifyIntervalSecs int      `json:"verifyIntervalSecs,omitempty" minimum:"3600" default:"86400"`
	StabilitySecs      int      `json:"stabilitySecs,omitempty" minimum:"30" default:"30"`
	ImportTemplate     *string  `json:"importTemplate,omitempty" maxLength:"512"`
	WritebackBackups   bool     `json:"writebackBackups"`
	BackupRoot         *string  `json:"backupRoot,omitempty" maxLength:"4096"`
	ProviderOrder      []string `json:"providerOrder" uniqueItems:"true" maxItems:"8" doc:"The online sources that apply to this library: the server's, when onlineLookup is on. A value sent here is ignored (ADR-0133)."`
	AutoFillTitleMatch bool     `json:"autoFillTitleMatch,omitempty" doc:"Whether a title-and-author match may be used for this library. A value sent here is ignored (ADR-0133)."`
	OnlineLookup       *bool    `json:"onlineLookup,omitempty" doc:"Whether this library's titles may be looked up online. Off for a new library; left out, a write keeps the current value."`
}

type CreateLibrary struct {
	Name   string        `json:"name" minLength:"1" maxLength:"200"`
	Config LibraryConfig `json:"config"`
	// Content is what the library holds (ADR-0126); it cannot change later. Left out, a library holds books.
	Content string `json:"content,omitempty" enum:"books,podcasts" doc:"What the library holds; fixed once created. Default books."`
}

type RootHealth struct {
	State     string  `json:"state" enum:"healthy,unavailable,identity_mismatch,unknown"`
	Detail    *string `json:"detail,omitempty"`
	CheckedAt *string `json:"checkedAt,omitempty" format:"date-time"`
}

type LibraryDetail struct {
	Library Library       `json:"library"`
	Config  LibraryConfig `json:"config"`
	Health  RootHealth    `json:"health"`
}
