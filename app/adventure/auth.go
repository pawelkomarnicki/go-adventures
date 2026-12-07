package adventure

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// signedInAccount resolves a cookie from the same state snapshot used for authorization.
func (a *Application) signedInAccount(r *http.Request, state State) Account {
	cookie, err := r.Cookie("adventure")
	if err != nil {
		return Account{}
	}
	login := state.Logins[hashSessionToken(cookie.Value)]
	if time.Now().After(login.Expires) {
		return Account{}
	}
	return state.Accounts[login.Account]
}

func derivePasswordHash(password, salt string) string {
	encoded, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(encoded)
}

func (a *Application) handleSignInOrRegister(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	password := r.FormValue("password")
	id := strings.ToLower(name)
	registering := r.PathValue("mode") == "register"
	if !registering && r.PathValue("mode") != "login" {
		http.NotFound(w, r)
		return
	}
	if len(name) < 3 || len(name) > 40 || len(password) < 10 || len(password) > 256 {
		renderPage(w, "home", pageView{Invite: trimmedFormValue(r, "invite"), Error: "Use a name of 3–40 characters and a password of 10–256 characters."})
		return
	}
	account := a.store.snapshot().Accounts[id]
	if registering {
		account = Account{ID: id, Name: name, Salt: newRandomToken()}
		account.Password = derivePasswordHash(password, account.Salt)
	} else {
		calculated := derivePasswordHash(password, account.Salt)
		if subtle.ConstantTimeCompare([]byte(calculated), []byte(account.Password)) != 1 {
			renderPage(w, "home", pageView{Invite: trimmedFormValue(r, "invite"), Error: "Check your account name and password."})
			return
		}
	}
	session := newRandomToken()
	expiry := time.Now().Add(14 * 24 * time.Hour)
	oldCookie, _ := r.Cookie("adventure")
	err := a.store.commit("", func(s *State) error {
		if registering {
			if _, exists := s.Accounts[id]; exists {
				return errors.New("that account name is already taken")
			}
			s.Accounts[id] = account
		}
		for key, login := range s.Logins {
			if time.Now().After(login.Expires) {
				delete(s.Logins, key)
			}
		}
		if oldCookie != nil {
			delete(s.Logins, hashSessionToken(oldCookie.Value))
		}
		s.Logins[hashSessionToken(session)] = Login{Account: id, Expires: expiry}
		return nil
	})
	if err != nil {
		writeFormError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "adventure", Value: session, Path: "/", Expires: expiry, HttpOnly: true, Secure: a.secureCookie, SameSite: http.SameSiteLaxMode})
	if invite := trimmedFormValue(r, "invite"); invite != "" {
		http.Redirect(w, r, "/?invite="+url.QueryEscape(invite)+"#join", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *Application) handleSignOut(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("adventure"); err == nil {
		if err := a.store.commit("", func(s *State) error { delete(s.Logins, hashSessionToken(cookie.Value)); return nil }); err != nil {
			writeFormError(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "adventure", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.secureCookie, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
