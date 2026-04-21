package memory

import "strings"

// parseSections splits Markdown content into named sections using `## ` headings
// as boundaries. Only top-level `## ` headings are treated as section delimiters;
// `###` and deeper sub-headings are treated as regular content lines.
// The returned map keys are heading names (without the `## ` prefix) and values
// are the trimmed body text that follows each heading up to the next `## ` heading.
func parseSections(content string) map[string]string {
	sections := make(map[string]string)
	if strings.TrimSpace(content) == "" {
		return sections
	}

	var currentSection string
	var buf strings.Builder

	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimRight(line, "\r")

		if strings.HasPrefix(line, "## ") {
			if currentSection != "" {
				sections[currentSection] = strings.TrimSpace(buf.String())
			}
			currentSection = strings.TrimPrefix(line, "## ")
			buf.Reset()
			continue
		}

		if currentSection != "" {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}

	if currentSection != "" {
		sections[currentSection] = strings.TrimSpace(buf.String())
	}

	return sections
}
