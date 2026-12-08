// Package agents lets AI agents act on Litara over the Model Context Protocol (ADR-0149). It holds the OAuth 2.1
// authorization server agents sign in through, the capability policy, the MCP tools and the agent audit log.
//
// An agent never does more than the person who approved it: on every call its access is the overlap of the
// capabilities ticked at consent, what the admin policy lets that person grant, and what the person may do in Litara
// now. Tools reach Litara through the same /api/v1 operations the apps use, so the existing library-grant and
// admin checks apply unchanged.
package agents

import (
	"slices"
	"strings"
)

// Capability is one OAuth scope an agent connection can hold.
type Capability struct {
	Name        string
	Tier        string // read, act or files
	Title       string
	Description string
	// DefaultOn marks capabilities ticked on the consent page unless the person unticks them.
	DefaultOn bool
}

// The tiers, from least to most risky.
const (
	TierRead  = "read"
	TierAct   = "act"
	TierFiles = "files"
)

// Who may grant a capability (agent_policy.grantable_by).
const (
	GrantAdmins   = "admins"
	GrantEveryone = "everyone"
	GrantNobody   = "nobody"
)

// OfflineAccess is accepted in a scope request (clients ask for it to get a refresh token) and always granted; it is
// not a capability.
const OfflineAccess = "offline_access"

// Capabilities lists every capability in display order.
var Capabilities = []Capability{
	{Name: "library:read", Tier: TierRead, Title: "Browse the library", DefaultOn: true,
		Description: "Search titles, authors and series, read title details and library statistics, in the libraries you can see."},
	{Name: "reading:read", Tier: TierRead, Title: "See your reading", DefaultOn: true,
		Description: "Your shelves, what you are reading, your reading statistics and goals."},
	{Name: "reading:write", Tier: TierAct, Title: "Change your shelves and notes",
		Description: "Save shelves and your personal fields on titles. Reading positions are never changed."},
	{Name: "upkeep:read", Tier: TierRead, Title: "See upkeep work", DefaultOn: true,
		Description: "Needs attention, scans, duplicates, missing files and chapter health."},
	{Name: "upkeep:recommend", Tier: TierAct, Title: "Suggest fixes", DefaultOn: true,
		Description: "Attach a suggested resolution to a Needs attention item for a person to apply."},
	{Name: "upkeep:scan", Tier: TierAct, Title: "Start and cancel scans", DefaultOn: true,
		Description: "Start or cancel library scans and metadata scans, and refresh podcasts."},
	{Name: "upkeep:resolve", Tier: TierAct, Title: "Resolve Needs attention",
		Description: "Resolve Needs attention items directly, without a person applying them."},
	{Name: "metadata:write", Tier: TierAct, Title: "Edit metadata",
		Description: "Edit edition and recording metadata and covers, and merge authors."},
	{Name: "files:write", Tier: TierFiles, Title: "Change files",
		Description: "Write metadata into files, import books and delete from the book drop. Each change needs confirming."},
}

// Lookup returns the named capability.
func Lookup(name string) (Capability, bool) {
	i := slices.IndexFunc(Capabilities, func(c Capability) bool { return c.Name == name })
	if i < 0 {
		return Capability{}, false
	}
	return Capabilities[i], true
}

// Policy maps a capability to who may grant it.
type Policy map[string]string

// Allows reports whether the policy lets a person with that role hold the capability.
func (p Policy) Allows(capability string, isAdmin bool) bool {
	switch p[capability] {
	case GrantEveryone:
		return true
	case GrantAdmins:
		return isAdmin
	}
	return false
}

// Effective is what a connection may use now: its granted capabilities that the policy still allows the person.
func Effective(granted []string, p Policy, isAdmin bool) []string {
	out := []string{}
	for _, c := range Capabilities {
		if slices.Contains(granted, c.Name) && p.Allows(c.Name, isAdmin) {
			out = append(out, c.Name)
		}
	}
	return out
}

// ParseScope splits an OAuth scope string into known capabilities, dropping offline_access and anything unknown.
// An empty request means every capability the person may grant.
func ParseScope(scope string) (caps []string, all bool) {
	fields := strings.Fields(scope)
	for _, f := range fields {
		if _, ok := Lookup(f); ok && !slices.Contains(caps, f) {
			caps = append(caps, f)
		}
	}
	return caps, len(fields) == 0 || (len(caps) == 0 && slices.Equal(fields, []string{OfflineAccess}))
}

// Names lists every capability name.
func Names() []string {
	out := make([]string, len(Capabilities))
	for i, c := range Capabilities {
		out[i] = c.Name
	}
	return out
}
