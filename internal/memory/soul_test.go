package memory

import (
	"strings"
	"testing"
)

func TestParseSoul_AllSections(t *testing.T) {
	content := `## Who You Are
I am a home butler.

## Tone
warm and helpful

## Hard Limits
never share data

## Capabilities
scheduling and reminders`

	soul := parseSoul(content)

	if soul.WhoYouAre != "I am a home butler." {
		t.Errorf("WhoYouAre: got %q", soul.WhoYouAre)
	}
	if soul.Tone != "warm and helpful" {
		t.Errorf("Tone: got %q", soul.Tone)
	}
	if soul.HardLimits != "never share data" {
		t.Errorf("HardLimits: got %q", soul.HardLimits)
	}
	if soul.Capabilities != "scheduling and reminders" {
		t.Errorf("Capabilities: got %q", soul.Capabilities)
	}
	if soul.RawContent != content {
		t.Errorf("RawContent not preserved")
	}
}

func TestParseSoul_UnknownSectionsInRawContentOnly(t *testing.T) {
	content := `## Who You Are
I am a butler.

## Custom Section
some custom content

## Tone
professional`

	soul := parseSoul(content)

	if soul.WhoYouAre != "I am a butler." {
		t.Errorf("WhoYouAre: got %q", soul.WhoYouAre)
	}
	if soul.Tone != "professional" {
		t.Errorf("Tone: got %q", soul.Tone)
	}
	// Unknown section must not appear in any typed field
	for _, field := range []string{soul.HardLimits, soul.Capabilities} {
		if strings.Contains(field, "some custom content") {
			t.Errorf("unknown section content leaked into typed field")
		}
	}
	// Unknown section content must appear in RawContent
	if !strings.Contains(soul.RawContent, "some custom content") {
		t.Errorf("unknown section content missing from RawContent")
	}
}

func TestParseSoul_EmptySections(t *testing.T) {
	content := `## Who You Are

## Tone

## Hard Limits

## Capabilities
`

	soul := parseSoul(content)

	if soul.WhoYouAre != "" {
		t.Errorf("WhoYouAre: expected empty, got %q", soul.WhoYouAre)
	}
	if soul.Tone != "" {
		t.Errorf("Tone: expected empty, got %q", soul.Tone)
	}
	if soul.HardLimits != "" {
		t.Errorf("HardLimits: expected empty, got %q", soul.HardLimits)
	}
	if soul.Capabilities != "" {
		t.Errorf("Capabilities: expected empty, got %q", soul.Capabilities)
	}
}

func TestAssembleSystemPrompt_StartsWithIdentityPreamble(t *testing.T) {
	soul := AgentSoul{
		WhoYouAre: "I am a butler.",
		Tone:      "warm",
	}
	identity := AgentIdentity{
		Name:     "Haebee",
		Role:     "home-butler",
		AgentID:  "haebee-001",
		Timezone: "Asia/Singapore",
	}

	prompt := soul.AssembleSystemPrompt(identity)

	expectedPreamble := "You are Haebee (home-butler). Your Agent ID is haebee-001. Your local timezone is Asia/Singapore."
	if !strings.HasPrefix(prompt, expectedPreamble) {
		t.Errorf("prompt does not start with identity preamble\ngot: %q", prompt[:min(len(prompt), 120)])
	}
}

func TestAssembleSystemPrompt_OmitsEmptySections(t *testing.T) {
	soul := AgentSoul{
		WhoYouAre:    "I am a butler.",
		Tone:         "",
		HardLimits:   "",
		Capabilities: "scheduling",
	}
	identity := AgentIdentity{
		Name:     "Haebee",
		Role:     "home-butler",
		AgentID:  "haebee-001",
		Timezone: "UTC",
	}

	prompt := soul.AssembleSystemPrompt(identity)

	if strings.Contains(prompt, "\n\n\n") {
		t.Errorf("prompt has consecutive blank lines from empty sections: %q", prompt)
	}
	if !strings.Contains(prompt, "I am a butler.") {
		t.Errorf("WhoYouAre missing from prompt")
	}
	if !strings.Contains(prompt, "scheduling") {
		t.Errorf("Capabilities missing from prompt")
	}
	parts := strings.Split(prompt, "\n\n")
	// preamble + WhoYouAre + Capabilities = 3 parts
	if len(parts) != 3 {
		t.Errorf("expected 3 parts (preamble + 2 non-empty sections), got %d: %v", len(parts), parts)
	}
}
