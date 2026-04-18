package memory

// AgentIdentity holds the parsed content of workspace/IDENTITY.md.
type AgentIdentity struct {
	Name     string
	AgentID  string
	Role     string
	Emoji    string
	Timezone string
}
