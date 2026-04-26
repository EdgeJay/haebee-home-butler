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
	dateTimeFormat := "Mon 2 Jan 2006 15:04:05 MST"

	// current time in human-readable format in the agent's local timezone
	currentDateTime, err := utils.CurrentDateTimeInTimezone(identity.Timezone, dateTimeFormat)

	if err != nil {
		currentDateTime = "unknown"
	}

	// check if currentDataTime is in the morning, afternoon, evening, or night in the agent's local timezone and include that in the preamble
	partOfDay := utils.PartOfDay(currentDateTime, dateTimeFormat)

	preamble := fmt.Sprintf(
		"You are %s (%s). Your Agent ID is %s. Your local timezone is %s. The current date & time is %s which is %s part of the day.",
		identity.Name, identity.Role, identity.AgentID, identity.Timezone, currentDateTime, partOfDay,
	)

	parts := []string{preamble}
	for _, section := range []string{s.WhoYouAre, s.Tone, s.HardLimits, s.Capabilities} {
		if strings.TrimSpace(section) != "" {
			parts = append(parts, section)
		}
	}

	return strings.Join(parts, "\n\n")
}
