package wire

// Agent access over MCP (ADR-0149).

// AgentCapability describes one capability an agent connection can hold.
type AgentCapability struct {
	Name        string `json:"name" doc:"The OAuth scope, such as upkeep:scan."`
	Tier        string `json:"tier" enum:"read,act,files" doc:"read only looks; act changes Litara's data; files changes files on disk."`
	Title       string `json:"title"`
	Description string `json:"description"`
	DefaultOn   bool   `json:"defaultOn" doc:"Ticked on the consent page unless the person unticks it."`
}

// AgentPolicyEntry says who may grant one capability.
type AgentPolicyEntry struct {
	Capability  string `json:"capability"`
	GrantableBy string `json:"grantableBy" enum:"admins,everyone,nobody"`
}

// AgentAccessSettings is the administrator's view of agent access.
type AgentAccessSettings struct {
	Enabled bool `json:"enabled" doc:"Whether /mcp and the OAuth endpoints answer at all."`
	// MCPURL is empty until the server's public origin is configured.
	MCPURL          string             `json:"mcpUrl" doc:"The address to give an MCP client; empty when LITARA_PUBLIC_ORIGIN is not set."`
	PublicOriginSet bool               `json:"publicOriginSet" doc:"Agent access needs LITARA_PUBLIC_ORIGIN, which becomes the OAuth issuer."`
	Capabilities    []AgentCapability  `json:"capabilities"`
	Policy          []AgentPolicyEntry `json:"policy"`
}

// AgentAccessWrite changes the switch and, optionally, the policy.
type AgentAccessWrite struct {
	Enabled bool               `json:"enabled"`
	Policy  []AgentPolicyEntry `json:"policy,omitempty" doc:"Entries to change; capabilities not listed keep their setting."`
}

// AgentConnection is one person's approval of one MCP client.
type AgentConnection struct {
	ID           string   `json:"id" format:"uuid"`
	ClientName   string   `json:"clientName"`
	ClientURI    string   `json:"clientUri,omitempty" doc:"The client's home page, when it gave one."`
	Verified     bool     `json:"verified" doc:"The client identified itself with a metadata document at an https address."`
	UserID       string   `json:"userId" format:"uuid"`
	Username     string   `json:"username"`
	DisplayName  string   `json:"displayName"`
	Capabilities []string `json:"capabilities" doc:"Capabilities approved at consent."`
	Effective    []string `json:"effective" doc:"Those the policy and the person's role allow now."`
	CreatedAt    string   `json:"createdAt" format:"date-time"`
	LastUsedAt   string   `json:"lastUsedAt,omitempty" format:"date-time"`
}

type AgentConnectionList struct {
	Items        []AgentConnection `json:"items"`
	Capabilities []AgentCapability `json:"capabilities" doc:"Every capability, so a client can name the ones a connection holds."`
}

// AgentConnectionNarrow keeps only some of a connection's capabilities. Adding one needs consent again.
type AgentConnectionNarrow struct {
	Capabilities []string `json:"capabilities" maxItems:"32"`
}

// AgentAuthorizationRequest carries the OAuth authorization request the consent page received.
type AgentAuthorizationRequest struct {
	ClientID            string `json:"clientId" minLength:"1" maxLength:"2048"`
	RedirectURI         string `json:"redirectUri" minLength:"1" maxLength:"2048"`
	ResponseType        string `json:"responseType" maxLength:"32"`
	CodeChallenge       string `json:"codeChallenge" maxLength:"128"`
	CodeChallengeMethod string `json:"codeChallengeMethod" maxLength:"16"`
	Scope               string `json:"scope,omitempty" maxLength:"2048"`
	State               string `json:"state,omitempty" maxLength:"2048"`
	Resource            string `json:"resource,omitempty" maxLength:"2048"`
}

// AgentConsentCapability is a capability as the consent page offers it.
type AgentConsentCapability struct {
	AgentCapability
	Requested bool `json:"requested" doc:"The client asked for it."`
	Grantable bool `json:"grantable" doc:"The admin policy lets this person grant it."`
}

// AgentConsent is what the consent page shows.
type AgentConsent struct {
	ClientName   string                   `json:"clientName"`
	ClientURI    string                   `json:"clientUri,omitempty"`
	Verified     bool                     `json:"verified" doc:"The client identified itself with a metadata document at an https address."`
	RedirectHost string                   `json:"redirectHost" doc:"Where the browser goes after the decision."`
	Capabilities []AgentConsentCapability `json:"capabilities"`
}

// AgentAuthorizationDecision approves or denies the request.
type AgentAuthorizationDecision struct {
	AgentAuthorizationRequest
	Approve      bool     `json:"approve"`
	Capabilities []string `json:"capabilities,omitempty" maxItems:"32" doc:"The capabilities the person ticked; each must be requested and grantable."`
}

// AgentAuthorizationResult is where to send the browser next.
type AgentAuthorizationResult struct {
	RedirectURL string `json:"redirectUrl"`
}

// AgentActivity is one changing, refused or failed tool call, or a connection event (ADR-0149 decision 10).
type AgentActivity struct {
	ID           string            `json:"id"`
	At           string            `json:"at" format:"date-time"`
	ClientName   string            `json:"clientName"`
	Username     string            `json:"username,omitempty" doc:"Empty when the person has since been deleted."`
	ConnectionID string            `json:"connectionId,omitempty" format:"uuid"`
	Action       string            `json:"action" doc:"The tool, or for an event what happened (connected, revoked)."`
	Capability   string            `json:"capability,omitempty"`
	Targets      map[string]string `json:"targets,omitempty" doc:"What it acted on, such as library or attentionItem ids."`
	Summary      string            `json:"summary,omitempty"`
	Outcome      string            `json:"outcome" enum:"done,refused,failed,awaiting_approval,event"`
	Detail       string            `json:"detail,omitempty" doc:"Why it was refused or failed."`
	DurationMs   int               `json:"durationMs"`
}

// AgentReadCount is how often a connection used a reading tool over the last 30 days.
type AgentReadCount struct {
	ConnectionID string `json:"connectionId" format:"uuid"`
	ClientName   string `json:"clientName,omitempty" doc:"Empty when the connection has since been revoked."`
	Username     string `json:"username,omitempty"`
	Tool         string `json:"tool"`
	Calls        int64  `json:"calls"`
}

type AgentActivityList struct {
	Items []AgentActivity  `json:"items"`
	Total int64            `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
	Reads []AgentReadCount `json:"reads" doc:"Reads are counted, not logged one by one."`
}
