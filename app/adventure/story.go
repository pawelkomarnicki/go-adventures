package adventure

import (
	"fmt"
	"strings"
)

// publicStoryEntries selects narration shared by the reader view and the Markdown export.
func publicStoryEntries(c *Campaign) []Entry {
	var entries []Entry
	for _, e := range c.visibleEntries("spectator", "") {
		switch e.Kind {
		case "scene", "introduction", "trigger", "resolution", "decision", "ending":
			entries = append(entries, e)
		}
	}
	return entries
}

func formatStoryMarkdown(c *Campaign) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n*%s*\n", c.Title, c.System)
	round := -1
	for _, e := range publicStoryEntries(c) {
		if e.Round != round {
			round = e.Round
			if round == 0 {
				b.WriteString("\n## Prologue\n")
			} else {
				fmt.Fprintf(&b, "\n## Round %d\n", round)
			}
		}
		b.WriteString("\n")
		if e.Kind == "introduction" {
			fmt.Fprintf(&b, "**%s**\n\n", e.Target)
		}
		b.WriteString(strings.TrimSpace(e.Text) + "\n")
	}
	return b.String()
}
