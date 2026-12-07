package adventure

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// handleCampaignAction validates access and rechecks authorization inside the write transaction.
func (a *Application) handleCampaignAction(w http.ResponseWriter, r *http.Request) {
	v, ok := a.loadCampaignPage(r, false)
	if !ok {
		http.NotFound(w, r)
		return
	}
	action := r.PathValue("action")
	if action == "suggest" {
		if v.Role != "gm" || v.Campaign.Phase != "Live" {
			http.NotFound(w, r)
			return
		}
		a.requestOllamaSuggestion(w, r, v)
		return
	}
	if action == "draft" {
		if v.Role != "gm" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			writeFormError(w, errors.New("upload Markdown files totaling less than 2 MB"))
			return
		}
		defer func() {
			if err := r.MultipartForm.RemoveAll(); err != nil {
				log.Printf("remove draft upload: %v", err)
			}
		}()
	}
	location := "/campaign/" + v.Campaign.ID
	err := a.store.commit(v.Campaign.ID, func(s *State) error {
		acc := a.signedInAccount(r, *s)
		c := s.Campaigns[v.Campaign.ID]
		role := c.roleFor(acc.ID, false)
		if role == "" {
			return errors.New("your session has expired")
		}
		if err := applyCampaignAction(c, acc, role, action, r); err != nil {
			return err
		}
		if action == "roll" {
			location += "#entry-" + c.Entries[len(c.Entries)-1].ID
		}
		return nil
	})
	if err != nil {
		writeFormError(w, err)
		return
	}
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func requiredActionText(r *http.Request) (string, error) {
	value := trimmedFormValue(r, "text")
	if value == "" || len(value) > 6000 {
		return "", errors.New("enter between 1 and 6,000 bytes of text")
	}
	return value, nil
}

// applyCampaignAction gates mutations by role and campaign phase before dispatching to the form handler.
func applyCampaignAction(c *Campaign, acc Account, role, action string, r *http.Request) error {
	gm := role == "gm"
	actor := acc.Name
	if !gm {
		actor = c.Characters[acc.ID].Name
		switch action {
		case "intro", "act", "roll":
		default:
			return errors.New("only the GM can perform this action")
		}
	}
	if action == "spectate" {
		c.Spectating = trimmedFormValue(r, "enabled") == "yes"
		c.appendEntry(Entry{Kind: "settings", Actor: actor, Text: fmt.Sprintf("Spectating enabled: %t", c.Spectating), Audience: "gm-only"})
		return nil
	}
	if c.Phase == "Complete" {
		return errors.New("this adventure has ended")
	}
	switch action {
	case "draft":
		return saveCampaignDraft(c, r)
	case "intro":
		return submitCharacterIntroduction(c, acc, actor, gm, r)
	case "sheet", "override":
		return updateCharacter(c, actor, action, r)
	case "start":
		return startCampaign(c, actor, r)
	default:
		if c.Phase != "Live" {
			return errors.New("start the campaign first")
		}
		return applyLiveAction(c, acc, actor, gm, action, r)
	}
}

// saveCampaignDraft validates the imported trigger definitions before replacing the draft.
func saveCampaignDraft(c *Campaign, r *http.Request) error {
	if c.Phase != "Draft" {
		return errors.New("the campaign draft is locked once play starts")
	}
	draft := r.FormValue("draft")
	files := r.MultipartForm.File["markdown"]
	if len(files) > 0 {
		var combined strings.Builder
		for _, header := range files {
			ext := strings.ToLower(filepath.Ext(header.Filename))
			if ext != ".md" && ext != ".markdown" {
				return errors.New("choose Markdown files")
			}
			f, err := header.Open()
			if err != nil {
				return err
			}
			b, err := io.ReadAll(f)
			closeErr := f.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			combined.Write(b)
			combined.WriteString("\n\n")
		}
		draft = combined.String()
	}
	triggers, err := parseDraftTriggers(draft)
	if err != nil {
		return err
	}
	c.Draft, c.Triggers = draft, triggers
	return nil
}

// submitCharacterIntroduction keeps each submission private until both parts are ready.
func submitCharacterIntroduction(c *Campaign, acc Account, actor string, gm bool, r *http.Request) error {
	p := c.Characters[acc.ID]
	if gm {
		p = c.Characters[trimmedFormValue(r, "target")]
	}
	if p == nil {
		return errors.New("choose a character")
	}
	text, err := requiredActionText(r)
	if err != nil {
		return err
	}
	kind := "character-flavor"
	if gm {
		kind = "gm-introduction"
	}
	if c.latestIntroduction(p.Name, "introduction") != "" {
		return errors.New("this character's introduction is already published")
	}
	c.appendEntry(Entry{Kind: kind, Actor: actor, Target: p.Name, Text: text, Audience: "player:" + p.Account})
	if c.latestIntroduction(p.Name, "gm-introduction") != "" && c.latestIntroduction(p.Name, "character-flavor") != "" {
		c.publishIntroduction(p.Name)
	}
	return nil
}

func updateCharacter(c *Campaign, actor, action string, r *http.Request) error {
	p := c.Characters[trimmedFormValue(r, "target")]
	if p == nil {
		return errors.New("choose a character")
	}
	if action == "sheet" {
		return saveCharacterStats(c, p, actor, r)
	}
	delta, err := parseFormInt(r, "hp", -10000, 10000)
	if err != nil {
		return err
	}
	item := trimmedFormValue(r, "item")
	if len(item) > 120 || (delta == 0 && item == "") {
		return errors.New("enter an HP adjustment or an item of up to 120 bytes")
	}
	actual := applyHPChange(p, delta)
	text := fmt.Sprintf("%s HP %+d (requested %+d)", p.Name, actual, delta)
	if item != "" {
		p.Items = append(p.Items, item)
		text += " · received " + item
	}
	c.appendEntry(Entry{Kind: "override", Actor: actor, Target: p.Name, Text: text, Delta: actual, Audience: "player:" + p.Account})
	return nil
}

func saveCharacterStats(c *Campaign, p *Character, actor string, r *http.Request) error {
	maximum, err := parseFormInt(r, "max_hp", 1, 10000)
	if err != nil {
		return err
	}
	modifier, err := parseFormInt(r, "modifier", -1000, 1000)
	if err != nil {
		return err
	}
	oldMax, oldModifier, oldHP := p.MaxHP, p.Modifier, p.HP
	p.MaxHP, p.Modifier = maximum, modifier
	if c.Phase == "Draft" {
		p.HP = maximum
	} else {
		p.HP = min(p.HP, maximum)
	}
	c.appendEntry(Entry{Kind: "sheet", Actor: actor, Target: p.Name, Text: fmt.Sprintf("Max HP %d → %d, modifier %+d → %+d, HP %d → %d", oldMax, maximum, oldModifier, modifier, oldHP, p.HP), Delta: p.HP - oldHP, Audience: "player:" + p.Account})
	return nil
}

func startCampaign(c *Campaign, actor string, r *http.Request) error {
	if c.Phase != "Draft" {
		return errors.New("this campaign has already started")
	}
	text, err := requiredActionText(r)
	if err != nil {
		return err
	}
	triggers, err := parseDraftTriggers(c.Draft)
	if err != nil {
		return err
	}
	c.Triggers, c.Phase, c.Round, c.Started = triggers, "Live", 1, time.Now().UTC()
	c.appendEntry(Entry{Kind: "scene", Actor: actor, Text: text})
	c.runRoundTriggers()
	return nil
}

func applyLiveAction(c *Campaign, acc Account, actor string, gm bool, action string, r *http.Request) error {
	switch action {
	case "round", "scene", "act", "finish", "resolve", "publish":
		reference := trimmedFormValue(r, "reference")
		if action == "resolve" && !c.hasPendingEntry(reference, "action", "resolution") {
			return errors.New("choose an unresolved player action")
		}
		if action == "publish" && !c.hasPendingEntry(reference, "suggestion", "decision", "discard") {
			return errors.New("that suggestion is no longer pending")
		}
		text, err := requiredActionText(r)
		if err != nil {
			return err
		}
		if action == "round" || action == "finish" {
			now := time.Now().UTC()
			c.runTimedTriggers(now, 100)
			if index, _ := c.nextDueTimedTrigger(now); index >= 0 {
				return errors.New("timed events are catching up, try again shortly")
			}
		}
		switch action {
		case "round":
			c.Round++
			c.appendEntry(Entry{Kind: "scene", Actor: actor, Text: text})
			c.runRoundTriggers()
		case "finish":
			names := make([]string, 0, len(c.Characters))
			for _, p := range c.Characters {
				names = append(names, p.Name)
			}
			slices.Sort(names)
			for _, name := range names {
				c.publishIntroduction(name)
			}
			c.appendEntry(Entry{Kind: "ending", Actor: actor, Text: text})
			c.Phase = "Complete"
		case "act":
			c.appendEntry(Entry{Kind: "action", Actor: actor, Text: text, Audience: "table"})
		case "resolve":
			return resolvePlayerAction(c, actor, reference, text, r)
		case "publish":
			c.appendEntry(Entry{Kind: "decision", Actor: actor, Text: text, Reference: reference})
		default:
			c.appendEntry(Entry{Kind: action, Actor: actor, Text: text})
		}
	case "discard":
		reference := trimmedFormValue(r, "reference")
		if !c.hasPendingEntry(reference, "suggestion", "decision", "discard") {
			return errors.New("that suggestion is no longer pending")
		}
		c.appendEntry(Entry{Kind: "discard", Actor: actor, Text: "Set the Ollama suggestion aside.", Reference: reference, Audience: "gm-only"})
	case "roll":
		return recordPlayerRoll(c, acc, actor, gm, r)
	default:
		return errors.New("unknown action")
	}
	return nil
}

// resolvePlayerAction records dice, HP changes, and narration in the same commit.
// Each entry links to the original action for the GM's audit.
func resolvePlayerAction(c *Campaign, actor, reference, text string, r *http.Request) error {
	resolution := Entry{Kind: "resolution", Actor: actor, Text: text, Reference: reference}
	dice, err := parseOptionalFormInt(r, "dice", 0, 20)
	if err != nil {
		return err
	}
	adjustment, err := parseOptionalFormInt(r, "hp", -10000, 10000)
	if err != nil {
		return err
	}
	if dice != 0 || adjustment != 0 {
		player := c.Characters[trimmedFormValue(r, "target")]
		if player == nil {
			return errors.New("choose a character for the roll or HP adjustment")
		}
		resolution.Target = player.Name
		if dice > 0 {
			sides, err := parseFormInt(r, "sides", 2, 1000)
			if err != nil {
				return err
			}
			roll := rollDice(player.Name, "Action resolution", dice, sides, player.Modifier)
			roll.Reference = reference
			c.appendEntry(roll)
		}
		if adjustment != 0 {
			applied := applyHPChange(player, adjustment)
			c.appendEntry(Entry{Kind: "effect", Actor: actor, Target: player.Name, Text: fmt.Sprintf("HP %+d (requested %+d)", applied, adjustment), Delta: applied, Reference: reference, Audience: "player:" + player.Account})
		}
	}
	c.appendEntry(resolution)
	return nil
}

func recordPlayerRoll(c *Campaign, acc Account, actor string, gm bool, r *http.Request) error {
	dice, err := parseFormInt(r, "dice", 1, 20)
	if err != nil {
		return err
	}
	sides, err := parseFormInt(r, "sides", 2, 1000)
	if err != nil {
		return err
	}
	modifier := 0
	if gm {
		modifier, err = parseFormInt(r, "modifier", -1000, 1000)
		if err != nil {
			return err
		}
	} else {
		modifier = c.Characters[acc.ID].Modifier
	}
	label := trimmedFormValue(r, "text")
	if len(label) > 300 {
		return errors.New("keep the roll label under 300 bytes")
	}
	e := rollDice(actor, label, dice, sides, modifier)
	if gm && trimmedFormValue(r, "private") == "yes" {
		e.Audience = "gm-only"
	}
	c.appendEntry(e)
	return nil
}

func rollDice(actor, label string, dice, sides, modifier int) Entry {
	e := Entry{Kind: "roll", Actor: actor, Text: label, Sides: sides, Modifier: modifier, Total: modifier}
	for range dice {
		result := rollDie(sides)
		e.Rolls = append(e.Rolls, result)
		e.Total += result
	}
	return e
}

// hasPendingEntry checks the original audit entry and its closure records to reject repeated submissions.
func (c *Campaign) hasPendingEntry(id, source string, closed ...string) bool {
	found := false
	for _, e := range c.Entries {
		if e.ID == id && e.Kind == source {
			found = true
		}
		if e.Reference == id {
			for _, kind := range closed {
				if e.Kind == kind {
					return false
				}
			}
		}
	}
	return found
}

func (c *Campaign) latestIntroduction(name, kind string) string {
	for i := len(c.Entries) - 1; i >= 0; i-- {
		entry := c.Entries[i]
		if entry.Target == name && entry.Kind == kind {
			return entry.Text
		}
	}
	return ""
}

func (c *Campaign) publishIntroduction(name string) {
	if c.latestIntroduction(name, "introduction") != "" {
		return
	}
	text := strings.TrimSpace(c.latestIntroduction(name, "gm-introduction") + "\n\n" +
		c.latestIntroduction(name, "character-flavor"))
	if text != "" {
		c.appendEntry(Entry{Kind: "introduction", Actor: name, Target: name, Text: text})
	}
}
