package wire

// GuideLinks tells any signed-in user whether the web app shows a guide link beside each page title (ADR-0158).
type GuideLinks struct {
	Enabled bool `json:"enabled" doc:"Whether a small mark beside each page title links to that feature's page in the Litara documentation."`
}

// GuideLinksChange turns the guide links on or off for everyone.
type GuideLinksChange struct {
	Enabled bool `json:"enabled" doc:"Show or hide the guide links beside page titles."`
}
