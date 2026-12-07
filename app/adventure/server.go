// Package adventure runs the Go Adventures campaign server and its background scheduler.
package adventure

import (
	"context"
	"io"
	"log"
	"net/http"
	"time"

	"go-adventures/web"
)

// Config specifies the database location, cookie security, and Ollama connection.
type Config struct {
	DataFile     string
	SecureCookie bool
	OllamaURL    string
	OllamaModel  string

	// HTTPClient is used for Ollama requests. A nil client uses a 90-second timeout.
	HTTPClient *http.Client
}

// Application owns the campaign store shared by its HTTP handler and scheduler.
type Application struct {
	store        *campaignStore
	secureCookie bool
	ollamaURL    string
	ollamaModel  string
	ollamaClient *http.Client
}

// New opens the database and prepares an application. The caller runs the HTTP server and scheduler.
func New(config Config) (*Application, error) {
	store, err := openCampaignStore(config.DataFile)
	if err != nil {
		return nil, err
	}
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	return &Application{
		store:        store,
		secureCookie: config.SecureCookie,
		ollamaURL:    config.OllamaURL,
		ollamaModel:  config.OllamaModel,
		ollamaClient: client,
	}, nil
}

// RunTriggerScheduler executes overdue timer events for each tick until the context
// is canceled or the clock channel closes. All writes go through the campaign store.
func (a *Application) RunTriggerScheduler(ctx context.Context, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case now, ok := <-ticks:
			if !ok {
				return
			}
			a.processTimedTriggers(now.UTC())
		}
	}
}

// processTimedTriggers checks a read-only snapshot first to skip idle campaigns.
// The write callback checks the phase again because a campaign can end meanwhile.
func (a *Application) processTimedTriggers(now time.Time) {
	for id, campaign := range a.store.snapshot().Campaigns {
		if campaign.Phase != "Live" {
			continue
		}
		if index, _ := campaign.nextDueTimedTrigger(now); index < 0 {
			continue
		}
		if err := a.store.commit(id, func(state *State) error {
			campaign := state.Campaigns[id]
			if campaign.Phase == "Live" {
				campaign.runTimedTriggers(now, 100)
			}
			return nil
		}); err != nil {
			log.Printf("process timed triggers for %s: %v", id, err)
		}
	}
}

// Handler registers the HTTP routes and applies shared request and response policies.
func (a *Application) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.showDashboard)
	mux.HandleFunc("POST /auth/{mode}", a.handleSignInOrRegister)
	mux.HandleFunc("POST /logout", a.handleSignOut)
	mux.HandleFunc("POST /campaigns", a.createCampaign)
	mux.HandleFunc("POST /join", a.joinCampaign)
	for _, base := range []string{"/campaign/{id}", "/watch/{id}"} {
		mux.HandleFunc("GET "+base, a.showCampaign)
		mux.HandleFunc("GET "+base+"/feed", a.showCampaign)
		mux.HandleFunc("GET "+base+"/story", a.showStoryRecap)
		mux.HandleFunc("GET "+base+"/events", a.streamCampaignUpdates)
		mux.HandleFunc("GET "+base+"/download/{export}", a.downloadCampaignFile)
	}
	mux.HandleFunc("POST /campaign/{id}/{action}", a.handleCampaignAction)
	mux.HandleFunc("GET /template.md", func(w http.ResponseWriter, r *http.Request) {
		downloadMarkdown(w, "campaign-template.md", draftTemplate)
	})
	for _, path := range []string{"style.css", "app.js", "notifications.js"} {
		mux.HandleFunc("GET /"+path, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, web.Files, path) })
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.WriteString(w, "ok\n"); err != nil {
			log.Printf("write health response: %v", err)
		}
	})
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		if r.Method == "POST" {
			r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		}
		protected.ServeHTTP(w, r)
	})
}
