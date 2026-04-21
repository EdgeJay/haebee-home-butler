package memory

import "strings"

// AgentIdentity holds the parsed content of workspace/IDENTITY.md.
type AgentIdentity struct {
	Name     string
	AgentID  string
	Role     string
	Emoji    string
	Timezone string
}

// parseIdentity parses IDENTITY.md content into an AgentIdentity.
// Fields are read from `- **Key**: Value` lines within the `## Identity` section.
// Duplicate keys use last-wins semantics. Missing fields receive defaults.
func parseIdentity(content string) AgentIdentity {
	identity := AgentIdentity{
		Name:     "Haebee",
		AgentID:  "haebee-001",
		Role:     "home-butler",
		Timezone: "UTC",
	}

	sections := parseSections(content)
	section, ok := sections["Identity"]
	if !ok {
		return identity
	}

	for _, line := range strings.Split(section, "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(line, "- **") {
			continue
		}
		// Extract key and value from `- **Key**: Value`
		inner := strings.TrimPrefix(line, "- **")
		sep := strings.Index(inner, "**:")
		if sep < 0 {
			continue
		}
		key := inner[:sep]
		rest := inner[sep+3:] // skip "**:"
		value := strings.TrimSpace(rest)

		switch key {
		case "Name":
			identity.Name = value
		case "Agent ID":
			identity.AgentID = value
		case "Role":
			identity.Role = value
		case "Emoji":
			identity.Emoji = value
		case "Timezone":
			identity.Timezone = value
		}
	}

	return identity
}
