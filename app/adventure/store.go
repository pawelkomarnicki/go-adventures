package adventure

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// State is the on-disk database schema. Field names also define the JSON keys.
type State struct {
	Accounts  map[string]Account
	Logins    map[string]Login
	Campaigns map[string]*Campaign
}

// campaignStore serializes writes and holds an immutable snapshot for concurrent readers.
type campaignStore struct {
	mu          sync.Mutex
	path        string
	state       State
	subscribers map[string]map[chan struct{}]bool
}

func openCampaignStore(path string) (*campaignStore, error) {
	s := &campaignStore{path: path, state: State{map[string]Account{}, map[string]Login{}, map[string]*Campaign{}}, subscribers: map[string]map[chan struct{}]bool{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &s.state); err != nil {
		return nil, err
	}
	return s, nil
}

// snapshot returns the last committed state. Callers must never modify the returned maps or records.
func (s *campaignStore) snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// cloneState detaches the nested maps, slices, and records before a writer receives them.
func cloneState(state State) State {
	b, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	var copy State
	if err = json.Unmarshal(b, &copy); err != nil {
		panic(err)
	}
	return copy
}

// commit applies a change to an isolated copy and publishes it only after the atomic rename succeeds.
// An empty campaign ID can be used for writes that do not affect a campaign feed.
func (s *campaignStore) commit(id string, fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneState(s.state)
	if err := fn(&next); err != nil {
		return err
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".adventures-*")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.Remove(f.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("remove temporary database: %v", err)
		}
	}()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), s.path); err != nil {
		return err
	}
	s.state = next
	for ch := range s.subscribers[id] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return nil
}

// subscribeToCampaign returns a buffered invalidation signal and its cleanup function.
// A single pending signal is enough because subscribers reload the latest committed state.
func (s *campaignStore) subscribeToCampaign(id string) (chan struct{}, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan struct{}, 1)
	if s.subscribers[id] == nil {
		s.subscribers[id] = map[chan struct{}]bool{}
	}
	s.subscribers[id][ch] = true
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subscribers[id], ch)
		if len(s.subscribers[id]) == 0 {
			delete(s.subscribers, id)
		}
	}
}
