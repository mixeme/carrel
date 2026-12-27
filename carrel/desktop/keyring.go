// The OS keychain (D-1.3, owner's decision of 15.12.2026): the sign-in secret
// lives here, not in the WebView profile. Windows Credential Manager, Secret
// Service on Linux, Keychain on macOS — one call each, by zalando/go-keyring.
package main

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

// errNotThere is what a keychain answers when there is no such entry; the
// tests' fake one answers it too.
var errNotThere = errors.New("carrel-desktop: no secret in the keychain")

// keyringService is the service name everything of Carrel sits under; the
// user part tells the instances apart (D-2: there may be several).
const keyringService = "Carrel"

// keyringUser names the one entry the app keeps for now: one instance, one
// secret. Several instances get their own user part with the address.
const keyringUser = "signin"

// secretStore is what keeps the secret. A variable for the tests: they put a
// map there instead of touching the real keychain.
var secretStore = secretStoreFuncs{set: keyring.Set, get: keyring.Get, del: keyring.Delete}

// secretStoreFuncs is the three things a keychain does.
type secretStoreFuncs struct {
	set func(service, user, secret string) error
	get func(service, user string) (string, error)
	del func(service, user string) error
}

// saveSecret puts the sign-in secret in the OS keychain.
func saveSecret(secret string) error {
	if secret == "" {
		return secretStore.del(keyringService, keyringUser)
	}
	return secretStore.set(keyringService, keyringUser, secret)
}

// loadSecret reads the sign-in secret back; empty means there is none.
func loadSecret() string {
	s, err := secretStore.get(keyringService, keyringUser)
	if err != nil {
		return ""
	}
	return s
}

// dropSecret removes the sign-in secret: the account is left (D-2) or the
// server refused it.
func dropSecret() error {
	return secretStore.del(keyringService, keyringUser)
}

// memoryStore keeps the secret in the process and nowhere else: a portable
// copy (D-7) writes nothing outside its folder, and the OS keychain is outside
// it. The next start signs in again.
func memoryStore() secretStoreFuncs {
	var mu sync.Mutex
	var kept string
	return secretStoreFuncs{
		set: func(_, _, secret string) error {
			mu.Lock()
			defer mu.Unlock()
			kept = secret
			return nil
		},
		get: func(_, _ string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			if kept == "" {
				return "", errNotThere
			}
			return kept, nil
		},
		del: func(_, _ string) error {
			mu.Lock()
			defer mu.Unlock()
			kept = ""
			return nil
		},
	}
}
