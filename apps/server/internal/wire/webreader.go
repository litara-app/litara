package wire

// WebReader tells any signed-in user whether the in-browser ebook and PDF reader is on (ADR-0131). When it is off,
// clients offer downloads instead. The comic reader is not covered.
type WebReader struct {
	Enabled bool `json:"enabled" doc:"Whether EPUB, FB2, MOBI/AZW3 and PDF books can be read in the browser."`
}

// WebReaderSettings is the administrator's view of the web reader switch (ADR-0131).
type WebReaderSettings struct {
	Enabled        bool `json:"enabled" doc:"The administrator's setting."`
	LockedByServer bool `json:"lockedByServer" doc:"The server is set up with LITARA_WEB_READER=off, which keeps the reader off whatever the administrator's setting."`
	Effective      bool `json:"effective" doc:"Whether the reader is on now: the administrator's setting, unless the server keeps it off."`
}

// WebReaderSettingsChange turns the web reader on or off.
type WebReaderSettingsChange struct {
	Enabled bool `json:"enabled" doc:"Turn the web reader on or off. Has no effect while the server keeps it off."`
}
