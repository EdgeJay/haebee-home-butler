package memory

import (
	"strings"
	"testing"
)

func TestParseAgentProcedures_AllSections(t *testing.T) {
	content := `## Every Session
- [ ] Greet the user.

## Task Workflows
### Reminders
1. Ask for text.

## Memory Rules
Remember names.

## Escalation
Escalate on money requests.`

	p := parseAgentProcedures(content)

	if p.EverySession == "" {
		t.Error("EverySession: expected non-empty")
	}
	if p.TaskWorkflows == "" {
		t.Error("TaskWorkflows: expected non-empty")
	}
	if p.MemoryRules == "" {
		t.Error("MemoryRules: expected non-empty")
	}
	if p.Escalation == "" {
		t.Error("Escalation: expected non-empty")
	}
	if p.RawContent != content {
		t.Error("RawContent not preserved")
	}
}

func TestParseAgentProcedures_AllowBlankLineAfterHeader(t *testing.T) {
	content := `## Every Session

- [ ] Greet the user.
`
	p := parseAgentProcedures(content)

	if p.EverySession == "" {
		t.Error("EverySession: expected non-empty")
	}
	if !strings.Contains(p.EverySession, "- [ ] Greet the user.") {
		t.Errorf("checklist line missing from EverySession:\n%s", p.EverySession)
	}
}

func TestParseAgentProcedures_ChecklistLinesPreserved(t *testing.T) {
	content := `## Every Session
- [ ] Greet the user by name.
- [x] Review prior session.
- [ ] Suggest one thing to try.`

	p := parseAgentProcedures(content)

	for _, line := range []string{
		"- [ ] Greet the user by name.",
		"- [x] Review prior session.",
		"- [ ] Suggest one thing to try.",
	} {
		if !strings.Contains(p.EverySession, line) {
			t.Errorf("checklist line %q missing from EverySession:\n%s", line, p.EverySession)
		}
	}
}

func TestParseAgentProcedures_EmptySections(t *testing.T) {
	content := `## Every Session

## Task Workflows

## Memory Rules

## Escalation
`

	p := parseAgentProcedures(content)

	for name, val := range map[string]string{
		"EverySession":  p.EverySession,
		"TaskWorkflows": p.TaskWorkflows,
		"MemoryRules":   p.MemoryRules,
		"Escalation":    p.Escalation,
	} {
		if val != "" {
			t.Errorf("%s: expected empty string, got %q", name, val)
		}
	}
}

func TestAssembleSystemBlock_OnlyNonEmptySectionsWithHeader(t *testing.T) {
	p := AgentProcedures{
		EverySession:  "- [ ] Greet the user.",
		TaskWorkflows: "",
		MemoryRules:   "Remember names.",
		Escalation:    "",
	}

	block := p.AssembleSystemPrompt()

	if !strings.HasPrefix(block, "# Agent Operating Instructions") {
		t.Errorf("block missing header, got: %q", block[:min(len(block), 60)])
	}
	if !strings.Contains(block, "## Every Session") {
		t.Error("Every Session section missing from block")
	}
	if !strings.Contains(block, "## Memory Rules") {
		t.Error("Memory Rules section missing from block")
	}
	if strings.Contains(block, "## Task Workflows") {
		t.Error("empty Task Workflows section must not appear in block")
	}
	if strings.Contains(block, "## Escalation") {
		t.Error("empty Escalation section must not appear in block")
	}
}

func TestAssembleSystemBlock_EmptyFileProducesEmptyBlock(t *testing.T) {
	p := parseAgentProcedures("")

	if p.AssembleSystemPrompt() != "" {
		t.Errorf("expected empty SystemBlock for empty file, got: %q", p.AssembleSystemPrompt())
	}
}
