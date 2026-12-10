package wire

// ServerVersion is the Litara version this server runs (ADR-0171), for any signed-in user.
type ServerVersion struct {
	Version string `json:"version" doc:"Semantic version of the running server, such as 2.6.0. A build that is not a release adds build metadata: 2.6.0+edge.<commit> for an edge image built from main after 2.6.0, 2.6.0+dev.<commit> for other builds."`
	Channel string `json:"channel" enum:"release,edge,dev" doc:"release for a release build, edge for an edge image built from main, dev for any other build."`
}

// UpdateRelease is a published Litara release.
type UpdateRelease struct {
	Version     string  `json:"version" doc:"The release's semantic version, without a leading v."`
	Name        string  `json:"name,omitempty" doc:"The release's title on GitHub, when it has one."`
	URL         string  `json:"url" format:"uri" doc:"The release's page on GitHub, with its notes."`
	PublishedAt *string `json:"publishedAt,omitempty" format:"date-time"`
}

// UpdateStatus tells administrators whether a newer Litara release is out (ADR-0171).
type UpdateStatus struct {
	ServerVersion
	CheckEnabled    bool           `json:"checkEnabled" doc:"Whether the server asks GitHub once a day for new releases. While off it never contacts GitHub for this."`
	CheckedAt       *string        `json:"checkedAt,omitempty" format:"date-time" doc:"When the server last asked; absent before the first check."`
	Latest          *UpdateRelease `json:"latest,omitempty" doc:"The newest published release found by semantic version (pre-releases only when this server runs one)."`
	UpdateAvailable bool           `json:"updateAvailable" doc:"Whether latest is newer than the running version. Build metadata is ignored, so an edge build of 2.6.0 is offered 2.7.0 but not 2.6.0."`
	Error           *string        `json:"error,omitempty" doc:"Why the last check failed; latest then stays what an earlier check found."`
}

// UpdateCheckChange turns the update check on or off.
type UpdateCheckChange struct {
	Enabled bool `json:"enabled" doc:"Ask GitHub once a day for new Litara releases."`
}
