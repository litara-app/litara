package wire

import "time"

// HardcoverAccount is the caller's own Hardcover connection and sync choices (ADR-0169). Tokens never appear here.
type HardcoverAccount struct {
	State       string             `json:"state" enum:"unavailable,disconnected,pending,connected,reconnect" doc:"unavailable: this server has no Hardcover app id. pending: a sign-in waits for approval on Hardcover. reconnect: Hardcover no longer accepts the sign-in."`
	Username    *string            `json:"username" maxLength:"128" nullable:"true" doc:"The connected Hardcover username."`
	ConnectedAt *time.Time         `json:"connectedAt" nullable:"true"`
	LastError   *string            `json:"lastError" maxLength:"512" nullable:"true" doc:"Why the last sign-in or sync step failed, in words for the person."`
	SignIn      *HardcoverSignIn   `json:"signIn,omitempty" required:"false" doc:"The waiting sign-in, present only while state is pending."`
	Sync        HardcoverSync      `json:"sync"`
	LastSync    *HardcoverLastSync `json:"lastSync,omitempty" required:"false" doc:"The last push to Hardcover (ADR-0170), present once connected."`
}

// HardcoverLastSync is the outcome of the caller's last push to Hardcover.
type HardcoverLastSync struct {
	At       *time.Time `json:"at" nullable:"true" doc:"When the last push ended; null before the first."`
	Sent     int64      `json:"sent" minimum:"0" doc:"Titles whose changes were sent in the last push."`
	Failed   int64      `json:"failed" minimum:"0" doc:"Titles Hardcover refused in the last push."`
	Error    *string    `json:"error" maxLength:"300" nullable:"true" doc:"Why the last push stopped early, in words for the person."`
	Running  bool       `json:"running" doc:"A push is running now."`
	Matched  int64      `json:"matched" minimum:"0" doc:"Titles matched to a Hardcover book."`
	NotFound int64      `json:"notFound" minimum:"0" doc:"Titles Hardcover did not have."`
}

// HardcoverUnmatchedList is the caller's titles that Hardcover did not have.
type HardcoverUnmatchedList struct {
	Items []HardcoverUnmatched `json:"items" maxItems:"200"`
}

type HardcoverUnmatched struct {
	TitleID string   `json:"titleId" format:"uuid"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
}

// HardcoverSignIn is a device sign-in waiting for approval: the person opens the address and enters the code.
type HardcoverSignIn struct {
	UserCode                string    `json:"userCode" maxLength:"64"`
	VerificationURI         string    `json:"verificationUri" maxLength:"1024" format:"uri"`
	VerificationURIComplete *string   `json:"verificationUriComplete" maxLength:"1024" nullable:"true" doc:"The address with the code already filled in, when Hardcover offers one."`
	ExpiresAt               time.Time `json:"expiresAt"`
	Interval                int64     `json:"interval" minimum:"1" maximum:"600" doc:"Seconds to wait between checks."`
}

// HardcoverSync is what the caller syncs with Hardcover in each direction. Everything starts off.
type HardcoverSync struct {
	Push HardcoverPush `json:"push" doc:"From Litara to Hardcover."`
	Pull HardcoverPull `json:"pull" doc:"From Hardcover to Litara."`
}

type HardcoverPush struct {
	Status   bool `json:"status" doc:"Reading status."`
	Progress bool `json:"progress" doc:"Reading and listening progress."`
	Dates    bool `json:"dates" doc:"Started and finished dates."`
	Rating   bool `json:"rating"`
	Review   bool `json:"review"`
	Owned    bool `json:"owned" doc:"Mark books in Litara as owned on Hardcover."`
}

type HardcoverPull struct {
	Status bool `json:"status" doc:"Reading status."`
	Dates  bool `json:"dates" doc:"Started and finished dates."`
	Rating bool `json:"rating"`
	Review bool `json:"review"`
}
