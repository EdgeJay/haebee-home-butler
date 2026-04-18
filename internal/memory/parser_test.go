package memory

import (
	"testing"
)

func TestParseSections_Normal(t *testing.T) {
	content := `## Tone
warm and helpful

## Hard Limits
no harm

## Capabilities
home control`

	sections := parseSections(content)

	if len(sections) != 3 {
		t.Fatalf("expected 3 sections, got %d", len(sections))
	}
	if sections["Tone"] != "warm and helpful" {
		t.Errorf("Tone: got %q", sections["Tone"])
	}
	if sections["Hard Limits"] != "no harm" {
		t.Errorf("Hard Limits: got %q", sections["Hard Limits"])
	}
	if sections["Capabilities"] != "home control" {
		t.Errorf("Capabilities: got %q", sections["Capabilities"])
	}
}

func TestParseSections_EmptyString(t *testing.T) {
	sections := parseSections("")
	if len(sections) != 0 {
		t.Errorf("expected empty map, got %d entries", len(sections))
	}
}

func TestParseSections_WhitespaceOnly(t *testing.T) {
	sections := parseSections("   \n\t\n  ")
	if len(sections) != 0 {
		t.Errorf("expected empty map for whitespace-only input, got %d entries", len(sections))
	}
}

func TestParseSections_SubHeadingsNotBoundaries(t *testing.T) {
	content := `## Who You Are
I am Haebee.

### Background
A helpful home butler.

## Tone
friendly`

	sections := parseSections(content)

	if len(sections) != 2 {
		t.Fatalf("expected 2 sections, got %d: %v", len(sections), sections)
	}

	whoYouAre := sections["Who You Are"]
	if !containsLine(whoYouAre, "### Background") {
		t.Errorf("expected ### sub-heading to be part of section body, got: %q", whoYouAre)
	}
	if !containsLine(whoYouAre, "A helpful home butler.") {
		t.Errorf("expected sub-heading content in section body, got: %q", whoYouAre)
	}
	if sections["Tone"] != "friendly" {
		t.Errorf("Tone: got %q", sections["Tone"])
	}
}

func containsLine(body, line string) bool {
	for _, l := range splitLines(body) {
		if l == line {
			return true
		}
	}
	return false
}

func splitLines(s string) []string {
	var lines []string
	for _, l := range splitNewline(s) {
		lines = append(lines, l)
	}
	return lines
}

func splitNewline(s string) []string {
	result := []string{}
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}
