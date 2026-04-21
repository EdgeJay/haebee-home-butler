package memory

import "testing"

func TestParseIdentity_AllFields(t *testing.T) {
	content := `## Identity
- **Name**: Butler
- **Agent ID**: butler-001
- **Role**: home-assistant
- **Emoji**: 🤖
- **Timezone**: America/New_York`

	id := parseIdentity(content)

	if id.Name != "Butler" {
		t.Errorf("Name: got %q", id.Name)
	}
	if id.AgentID != "butler-001" {
		t.Errorf("AgentID: got %q", id.AgentID)
	}
	if id.Role != "home-assistant" {
		t.Errorf("Role: got %q", id.Role)
	}
	if id.Emoji != "🤖" {
		t.Errorf("Emoji: got %q", id.Emoji)
	}
	if id.Timezone != "America/New_York" {
		t.Errorf("Timezone: got %q", id.Timezone)
	}
}

func TestParseIdentity_DefaultName(t *testing.T) {
	content := `## Identity
- **Agent ID**: test-001
- **Role**: home-butler
- **Timezone**: UTC`

	id := parseIdentity(content)

	if id.Name != "Haebee" {
		t.Errorf("Name default: got %q, want %q", id.Name, "Haebee")
	}
}

func TestParseIdentity_DefaultAgentID(t *testing.T) {
	content := `## Identity
- **Name**: Haebee
- **Role**: home-butler
- **Timezone**: UTC`

	id := parseIdentity(content)

	if id.AgentID != "haebee-001" {
		t.Errorf("AgentID default: got %q, want %q", id.AgentID, "haebee-001")
	}
}

func TestParseIdentity_DefaultRole(t *testing.T) {
	content := `## Identity
- **Name**: Haebee
- **Agent ID**: haebee-001
- **Timezone**: UTC`

	id := parseIdentity(content)

	if id.Role != "home-butler" {
		t.Errorf("Role default: got %q, want %q", id.Role, "home-butler")
	}
}

func TestParseIdentity_DefaultTimezone(t *testing.T) {
	content := `## Identity
- **Name**: Haebee
- **Agent ID**: haebee-001
- **Role**: home-butler`

	id := parseIdentity(content)

	if id.Timezone != "UTC" {
		t.Errorf("Timezone default: got %q, want %q", id.Timezone, "UTC")
	}
}

func TestParseIdentity_DuplicateKeysLastWins(t *testing.T) {
	content := `## Identity
- **Name**: First
- **Name**: Second
- **Timezone**: Asia/Tokyo
- **Timezone**: Europe/London`

	id := parseIdentity(content)

	if id.Name != "Second" {
		t.Errorf("duplicate Name: got %q, want %q", id.Name, "Second")
	}
	if id.Timezone != "Europe/London" {
		t.Errorf("duplicate Timezone: got %q, want %q", id.Timezone, "Europe/London")
	}
}

func TestParseIdentity_EmptyFileReturnsDefaults(t *testing.T) {
	for _, content := range []string{"", "   \n\t\n  "} {
		id := parseIdentity(content)

		if id.Name != "Haebee" {
			t.Errorf("Name: got %q, want default", id.Name)
		}
		if id.AgentID != "haebee-001" {
			t.Errorf("AgentID: got %q, want default", id.AgentID)
		}
		if id.Role != "home-butler" {
			t.Errorf("Role: got %q, want default", id.Role)
		}
		if id.Timezone != "UTC" {
			t.Errorf("Timezone: got %q, want default", id.Timezone)
		}
	}
}
