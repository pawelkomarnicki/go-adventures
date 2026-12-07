package adventure

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

// requestOllamaSuggestion calls Ollama outside the store lock, then rechecks GM access before saving.
func (a *Application) requestOllamaSuggestion(w http.ResponseWriter, r *http.Request, v pageView) {
	var context strings.Builder
	entries := slices.Clone(v.Entries[:min(25, len(v.Entries))])
	slices.Reverse(entries)
	for _, e := range entries {
		if e.Kind == "suggestion" || e.Kind == "discard" {
			continue
		}
		fmt.Fprintf(&context, "Round %d, %s (%s): %s", e.Round, e.Actor, e.Kind, e.Text)
		if e.Kind == "roll" {
			fmt.Fprintf(&context, " %dd%d %+d = %d.", len(e.Rolls), e.Sides, e.Modifier, e.Total)
		}
		context.WriteByte('\n')
	}
	truncate := func(s string, n int) string { runes := []rune(s); return string(runes[:min(n, len(runes))]) }
	payload, _ := json.Marshal(map[string]any{
		"model": a.ollamaModel, "stream": false,
		"system":  "You are the game master's RPG assistant. Suggest a concise next beat, addressing player actions where relevant. Follow the campaign's stated assistance level. Do not speak as the game master or declare player choices.",
		"prompt":  fmt.Sprintf("System: %s\nCampaign draft:\n%s\nRecent play:\n%s\nGM request: %s", v.Campaign.System, truncate(v.Campaign.Draft, 10000), truncate(context.String(), 14000), truncate(trimmedFormValue(r, "prompt"), 2000)),
		"options": map[string]int{"num_ctx": 8192, "num_predict": 250},
	})
	req, err := http.NewRequestWithContext(r.Context(), "POST", strings.TrimRight(a.ollamaURL, "/")+"/api/generate", bytes.NewReader(payload))
	if err != nil {
		writeFormError(w, errors.New("invalid Ollama endpoint"))
		return
	}
	req.Header.Set("Content-Type", "Application/json")
	response, err := a.ollamaClient.Do(req)
	if err != nil {
		writeFormError(w, errors.New("could not reach Ollama, check that it is running and the model is installed"))
		return
	}
	defer func() {
		// The body is read-only and the response has already been processed.
		_ = response.Body.Close()
	}()
	var result struct{ Response string }
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result) != nil || strings.TrimSpace(result.Response) == "" {
		writeFormError(w, errors.New("could not generate a suggestion with Ollama, check the installed model"))
		return
	}
	err = a.store.commit(v.Campaign.ID, func(s *State) error {
		c := s.Campaigns[v.Campaign.ID]
		acc := a.signedInAccount(r, *s)
		if c.Phase != "Live" || c.roleFor(acc.ID, false) != "gm" {
			return errors.New("this campaign is no longer available for suggestions")
		}
		c.appendEntry(Entry{Kind: "suggestion", Actor: a.ollamaModel, Text: truncate(strings.TrimSpace(result.Response), 1500), Audience: "gm-only"})
		return nil
	})
	if err != nil {
		writeFormError(w, err)
		return
	}
	http.Redirect(w, r, "/campaign/"+v.Campaign.ID, http.StatusSeeOther)
}
