package memory

import "strings"

// AgentProcedures holds the parsed content of workspace/AGENTS.md.
type AgentProcedures struct {
	EverySession  string
	TaskWorkflows string
	MemoryRules   string
	Escalation    string
	RawContent    string
	SystemBlock   string
}

// parseAgentProcedures parses AGENTS.md content into an AgentProcedures.
// Checklist lines are preserved verbatim. The SystemBlock field is assembled
// immediately from all non-empty sections.
func parseAgentProcedures(content string) AgentProcedures {
	p := AgentProcedures{RawContent: content}
	sections := parseSections(content)

	p.EverySession = sections["Every Session"]
	p.TaskWorkflows = sections["Task Workflows"]
	p.MemoryRules = sections["Memory Rules"]
	p.Escalation = sections["Escalation"]
	p.SystemBlock = p.AssembleSystemPrompt()

	return p
}

// AssembleSystemPrompt builds the system block injected as part of system prompt
// into LLM calls. Non-empty sections are joined under a "# Agent Operating Instructions"
// header; empty sections are omitted. Returns an empty string if all sections
// are empty.
func (p AgentProcedures) AssembleSystemPrompt() string {
	type namedSection struct {
		heading string
		content string
	}

	ordered := []namedSection{
		{"Every Session", p.EverySession},
		{"Task Workflows", p.TaskWorkflows},
		{"Memory Rules", p.MemoryRules},
		{"Escalation", p.Escalation},
	}

	var parts []string
	for _, s := range ordered {
		if strings.TrimSpace(s.content) != "" {
			parts = append(parts, "## "+s.heading+"\n"+s.content)
		}
	}

	if len(parts) == 0 {
		return ""
	}

	return "# Agent Operating Instructions\n\n" + strings.Join(parts, "\n\n")
}
