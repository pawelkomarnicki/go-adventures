package adventure

import (
	"time"
)

// Account stores a case-insensitive ID, a display name, and salted password credentials.
type Account struct {
	ID       string
	Name     string
	Salt     string
	Password string
}

// Login associates a hashed session token with an account until expiry.
type Login struct {
	Account string
	Expires time.Time
}

// Character holds the campaign-specific sheet for a player account.
type Character struct {
	Account, Name       string
	HP, MaxHP, Modifier int
	Items               []string
}

// Trigger describes an event configured in a campaign draft. Exactly one interval is active.
type Trigger struct {
	Name         string `json:"name"`
	Text         string `json:"text"`
	EveryRounds  int    `json:"every_rounds,omitempty"`
	EverySeconds int    `json:"every_seconds,omitempty"`
	Damage       int    `json:"damage,omitempty"`
	Target       string `json:"target,omitempty"`
}

// Entry records one event in the audit. Reference links outcomes to their originating entry.
// ScheduledAt is set for timer triggers, and TriggerIndex is one-based.
type Entry struct {
	ID                                   string
	Kind                                 string
	Actor                                string
	Text                                 string
	Audience                             string // Empty is public, otherwise table, gm-only, or player:<account ID>.
	Target                               string
	Reference                            string
	At                                   time.Time
	Round, Sides, Modifier, Total, Delta int
	Rolls                                []int
	TriggerIndex                         int
	ScheduledAt                          time.Time
}

// Campaign contains the draft, current play state, and chronological audit log.
type Campaign struct {
	ID, GM, Title, System, Draft, Invite string
	Spectating                           bool
	Phase                                string
	Round                                int
	Started                              time.Time
	Characters                           map[string]*Character
	Triggers                             []Trigger
	Entries                              []Entry
}
