package memory

import (
	"fmt"
	"strings"

	"github.com/EdgeJay/haebee-home-butler/internal/utils"
)

// AgentSoul holds the parsed content of workspace/SOUL.md.
type AgentSoul struct {
	WhoYouAre    string
	Tone         string
	HardLimits   string
	Capabilities string
	RawContent   string
}

// parseSoul parses SOUL.md content into an AgentSoul.
// Unknown sections are stored in RawContent only.
func parseSoul(content string) AgentSoul {
	soul := AgentSoul{RawContent: content}
	sections := parseSections(content)

	soul.WhoYouAre = sections["Who You Are"]
	soul.Tone = sections["Tone"]
	soul.HardLimits = sections["Hard Limits"]
	soul.Capabilities = sections["Capabilities"]

	return soul
}

// AssembleSystemPrompt builds the LLM system prompt by prepending the identity
// preamble to all non-empty SOUL.md sections joined with double newlines.
func (s AgentSoul) AssembleSystemPrompt(identity AgentIdentity) string {
	// current time in human-readable format in the agent's local timezone
	currentDateTime, err := utils.CurrentDateTimeInTimezone(identity.Timezone)
	if err != nil {
		currentDateTime = "unknown"
	}
	preamble := fmt.Sprintf(
		"You are %s (%s). Your Agent ID is %s. Your local timezone is %s. The current date & time is %s.",
		identity.Name, identity.Role, identity.AgentID, identity.Timezone, currentDateTime,
	)

	parts := []string{preamble}
	for _, section := range []string{s.WhoYouAre, s.Tone, s.HardLimits, s.Capabilities} {
		if strings.TrimSpace(section) != "" {
			parts = append(parts, section)
		}
	}

	return strings.Join(parts, "\n\n")
}
