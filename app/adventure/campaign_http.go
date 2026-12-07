package adventure

import (
	"cmp"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
)

func (a *Application) showDashboard(w http.ResponseWriter, r *http.Request) {
	s := a.store.snapshot()
	user := a.signedInAccount(r, s)
	v := pageView{Name: user.Name, Invite: r.URL.Query().Get("invite")}
	for _, c := range s.Campaigns {
		if role := c.roleFor(user.ID, false); role != "" {
			v.Cards = append(v.Cards, campaignCard{c.ID, c.Title, c.System, c.Phase, role, c.Round})
		}
	}
	slices.SortFunc(v.Cards, func(a, b campaignCard) int { return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID)) })
	renderPage(w, "home", v)
}

func (a *Application) createCampaign(w http.ResponseWriter, r *http.Request) {
	user := a.signedInAccount(r, a.store.snapshot())
	if user.ID == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	title, system := trimmedFormValue(r, "title"), trimmedFormValue(r, "system")
	if title == "" || len(title) > 120 || system == "" || len(system) > 100 {
		writeFormError(w, errors.New("enter a campaign title and game system"))
		return
	}
	id := newRandomToken()
	triggers, err := parseDraftTriggers(draftTemplate)
	if err != nil {
		writeFormError(w, err)
		return
	}
	err = a.store.commit(id, func(s *State) error {
		s.Campaigns[id] = &Campaign{ID: id, GM: user.ID, Title: title, System: system, Draft: draftTemplate, Triggers: triggers, Invite: newRandomToken(), Phase: "Draft", Characters: map[string]*Character{}}
		return nil
	})
	if err != nil {
		writeFormError(w, err)
		return
	}
	http.Redirect(w, r, "/campaign/"+id, http.StatusSeeOther)
}

func (a *Application) joinCampaign(w http.ResponseWriter, r *http.Request) {
	user := a.signedInAccount(r, a.store.snapshot())
	if user.ID == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	code, name := trimmedFormValue(r, "invite"), trimmedFormValue(r, "character")
	if code == "" || name == "" || len(name) > 60 {
		writeFormError(w, errors.New("enter an invite code and a character name"))
		return
	}
	var id string
	for key, c := range a.store.snapshot().Campaigns {
		if c.Invite == code {
			id = key
			break
		}
	}
	if id == "" {
		http.NotFound(w, r)
		return
	}
	err := a.store.commit(id, func(s *State) error {
		c := s.Campaigns[id]
		if c.roleFor(user.ID, false) != "" {
			return nil
		}
		if c.Phase == "Complete" {
			return errors.New("this adventure has ended")
		}
		for _, p := range c.Characters {
			if strings.EqualFold(name, p.Name) {
				return errors.New("that character name is already in use")
			}
		}
		c.Characters[user.ID] = &Character{Account: user.ID, Name: name, HP: 10, MaxHP: 10}
		c.appendEntry(Entry{Kind: "party", Actor: name, Text: "Joins the party.", Audience: "table"})
		return nil
	})
	if err != nil {
		writeFormError(w, err)
		return
	}
	http.Redirect(w, r, "/campaign/"+id, http.StatusSeeOther)
}

// loadCampaignPage checks access before assembling entries and controls for the viewer.
func (a *Application) loadCampaignPage(r *http.Request, spectator bool) (pageView, bool) {
	s := a.store.snapshot()
	acc := a.signedInAccount(r, s)
	c := s.Campaigns[r.PathValue("id")]
	if c == nil {
		return pageView{}, false
	}
	role := c.roleFor(acc.ID, spectator)
	if role == "" {
		return pageView{}, false
	}
	v := pageView{Name: acc.Name, Role: role, Campaign: c, Player: c.Characters[acc.ID], Entries: c.visibleEntries(role, acc.ID)}
	if role == "gm" {
		v.Pending = map[string]bool{}
		for _, e := range v.Entries {
			switch e.Kind {
			case "action", "suggestion":
				v.Pending[e.ID] = true
			case "resolution", "decision", "discard":
				delete(v.Pending, e.Reference)
			}
		}
		for _, p := range c.Characters {
			v.Party = append(v.Party, p)
		}
		slices.SortFunc(v.Party, func(a, b *Character) int { return cmp.Compare(a.Name, b.Name) })
	}
	if role != "spectator" {
		slices.Reverse(v.Entries)
	}
	return v, true
}

func isSpectatorRequest(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/watch/") }
func (a *Application) showCampaign(w http.ResponseWriter, r *http.Request) {
	v, ok := a.loadCampaignPage(r, isSpectatorRequest(r))
	if !ok {
		http.NotFound(w, r)
		return
	}
	name := "campaign"
	if strings.HasSuffix(r.URL.Path, "/feed") {
		name = "feed"
	}
	renderPage(w, name, v)
}

func (a *Application) showStoryRecap(w http.ResponseWriter, r *http.Request) {
	v, ok := a.loadCampaignPage(r, isSpectatorRequest(r))
	if !ok || v.Campaign.Phase != "Complete" {
		http.NotFound(w, r)
		return
	}
	v.Recap = publicStoryEntries(v.Campaign)
	renderPage(w, "recap", v)
}

func (a *Application) downloadCampaignFile(w http.ResponseWriter, r *http.Request) {
	v, ok := a.loadCampaignPage(r, isSpectatorRequest(r))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if r.PathValue("export") == "draft.md" && v.Role == "gm" {
		downloadMarkdown(w, "campaign.md", v.Campaign.Draft)
		return
	}
	if r.PathValue("export") == "audit.json" && v.Role == "gm" {
		w.Header().Set("Content-Type", "Application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="campaign-audit.json"`)
		if err := json.NewEncoder(w).Encode(struct {
			Campaign, System string
			Triggers         []Trigger
			Entries          []Entry
		}{v.Campaign.Title, v.Campaign.System, v.Campaign.Triggers, v.Campaign.Entries}); err != nil {
			log.Print(err)
		}
		return
	}
	if r.PathValue("export") != "story.md" || v.Campaign.Phase != "Complete" {
		http.NotFound(w, r)
		return
	}
	downloadMarkdown(w, "adventure.md", formatStoryMarkdown(v.Campaign))
}
