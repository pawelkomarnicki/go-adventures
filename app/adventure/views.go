package adventure

import (
	"html/template"
	"log"
	"net/http"
	"time"

	"go-adventures/web"
)

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"date": func(t time.Time) string { return t.Format("02 Jan · 15:04 UTC") },
}).ParseFS(web.Files, "*.html"))

type campaignCard struct {
	ID, Title, System, Phase, Role string
	Round                          int
}
type pageView struct {
	Recap             []Entry
	Invite            string
	Pending           map[string]bool
	Name, Role, Error string
	Cards             []campaignCard
	Campaign          *Campaign
	Party             []*Character
	Player            *Character
	Entries           []Entry
}

func renderPage(w http.ResponseWriter, name string, value pageView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pages.ExecuteTemplate(w, name, value); err != nil {
		log.Print(err)
	}
}
