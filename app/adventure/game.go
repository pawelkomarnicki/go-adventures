package adventure

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const draftTemplate = `# Story context

Describe the setting and opening situation.

## Desired story arc

Describe what the characters might achieve.

## Level of assistance

Describe the types of suggestions the GM wants.

## Monster compendium

Describe monsters, their behavior, and when they act.

## NPCs

Describe recurring characters and their goals.

## Encounters

Describe locations, threats, and possible outcomes.

## Chronological events

Describe events that occur as time passes.

` + "\x60\x60\x60triggers\n" + `[
  {"name":"Watch bell","text":"A watch bell echoes from the keep.","every_rounds":2},
  {"name":"Rising mist","text":"The mist thickens around the trail.","every_seconds":300}
]
` + "\x60\x60\x60\n"

// parseDraftTriggers extracts strictly validated JSON arrays from fenced triggers blocks.
func parseDraftTriggers(draft string) ([]Trigger, error) {
	var triggers []Trigger
	var block strings.Builder
	inside := false
	for _, line := range strings.Split(draft, "\n") {
		if strings.TrimSpace(line) == "```triggers" && !inside {
			inside = true
			continue
		}
		if inside && strings.TrimSpace(line) == "```" {
			var batch []Trigger
			dec := json.NewDecoder(strings.NewReader(block.String()))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&batch); err != nil || !json.Valid([]byte(block.String())) {
				return nil, errors.New("a triggers block must contain a valid JSON array")
			}
			triggers = append(triggers, batch...)
			block.Reset()
			inside = false
			continue
		}
		if inside {
			block.WriteString(line + "\n")
		}
	}
	if inside {
		return nil, errors.New("close the triggers block with three backticks")
	}
	if len(triggers) > 30 {
		return nil, errors.New("use at most 30 automated triggers")
	}
	for _, t := range triggers {
		if strings.TrimSpace(t.Name) == "" || len(t.Name) > 120 || len(t.Text) > 2000 ||
			t.EveryRounds < 0 || t.EveryRounds > 10000 || t.EverySeconds < 0 || t.EverySeconds > 86400 ||
			(t.EveryRounds == 0) == (t.EverySeconds == 0) || (t.EverySeconds > 0 && t.EverySeconds < 5) ||
			t.Damage < 0 || t.Damage > 10000 || (t.Damage > 0 && strings.TrimSpace(t.Target) == "") {
			return nil, errors.New("each trigger needs a name and one interval (1–10,000 rounds or 5–86,400 seconds), and damage requires a character name")
		}
	}
	return triggers, nil
}

// roleFor checks player membership or public spectator access for the requested view.
func (c *Campaign) roleFor(id string, spectator bool) string {
	if spectator {
		if c.Spectating {
			return "spectator"
		}
		return ""
	}
	if id != "" && c.GM == id {
		return "gm"
	}
	if c.Characters[id] != nil {
		return "player"
	}
	return ""
}

func (c *Campaign) appendEntry(e Entry) {
	e.ID = newRandomToken()
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	e.Round = c.Round
	c.Entries = append(c.Entries, e)
}

func (c *Campaign) executeTrigger(index int, scheduled time.Time) {
	t := c.Triggers[index]
	e := Entry{Kind: "trigger", Actor: t.Name, Text: t.Text, TriggerIndex: index + 1, ScheduledAt: scheduled}
	if t.Damage > 0 {
		found := false
		for _, p := range c.Characters {
			if strings.EqualFold(p.Name, t.Target) {
				found = true
				e.Target = p.Name
				e.Delta = applyHPChange(p, -t.Damage)
				e.Text += fmt.Sprintf(" %s loses %d HP.", p.Name, -e.Delta)
				break
			}
		}
		if !found {
			e.Text += fmt.Sprintf(" Target %s was absent.", t.Target)
		}
	}
	c.appendEntry(e)
}

func applyHPChange(p *Character, amount int) int {
	old := p.HP
	p.HP = max(0, min(p.MaxHP, p.HP+amount))
	return p.HP - old
}

func (c *Campaign) runRoundTriggers() {
	for i, t := range c.Triggers {
		if t.EveryRounds > 0 && c.Round%t.EveryRounds == 0 {
			c.executeTrigger(i, time.Time{})
		}
	}
}

// nextTimedTrigger derives the next deadline from scheduled time so delays do not shift the cadence.
func (c *Campaign) nextTimedTrigger(index int) time.Time {
	interval := time.Duration(c.Triggers[index].EverySeconds) * time.Second
	for i := len(c.Entries) - 1; i >= 0; i-- {
		e := c.Entries[i]
		if e.TriggerIndex == index+1 && !e.ScheduledAt.IsZero() {
			return e.ScheduledAt.Add(interval)
		}
	}
	return c.Started.Add(interval)
}

func (c *Campaign) nextDueTimedTrigger(now time.Time) (int, time.Time) {
	index := -1
	var next time.Time
	for i, t := range c.Triggers {
		if t.EverySeconds == 0 {
			continue
		}
		due := c.nextTimedTrigger(i)
		if !due.After(now) && (next.IsZero() || due.Before(next)) {
			index, next = i, due
		}
	}
	return index, next
}

// runTimedTriggers processes deadlines in chronological order, with a limit per transaction.
func (c *Campaign) runTimedTriggers(now time.Time, limit int) {
	for i := 0; i < limit; i++ {
		index, due := c.nextDueTimedTrigger(now)
		if index < 0 {
			return
		}
		c.executeTrigger(index, due)
	}
}

// visibleEntries filters private audit entries and substitutes finished introductions for their drafts.
func (c *Campaign) visibleEntries(role, id string) []Entry {
	entries := make([]Entry, 0)
	introduced := map[string]bool{}
	for _, e := range c.Entries {
		if e.Kind == "introduction" {
			introduced[e.Target] = true
		}
	}
	for _, e := range c.Entries {
		if (e.Kind == "gm-introduction" || e.Kind == "character-flavor") && introduced[e.Target] {
			continue
		}
		switch e.Audience {
		case "":
			entries = append(entries, e)
		case "table":
			if role == "gm" || role == "player" {
				entries = append(entries, e)
			}
		default:
			if role == "gm" || (role == "player" && e.Audience == "player:"+id) {
				entries = append(entries, e)
			}
		}
	}
	return entries
}
