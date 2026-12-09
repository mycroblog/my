// SPDX-License-Identifier: AGPL-3.0-only

package activitypub_test

import (
	"net/http"
	"slices"
	"testing"
)

// pendingKeyID is a key whose actor is not stored: the fake Objects leaves it pending.
const pendingKeyID = "https://" + followerDomain + "/users/f#main-key"

// TestPublicObjectsDoNotWaitForAKey checks that a GET of a public object signed with a key that
// is not stored is answered as anonymous without waiting for the key (AwaitKey), and has the key
// fetched after the answer (ResolveKeyLater), when authorized fetch is off (ADR-0006 §4).
func TestPublicObjectsDoNotWaitForAKey(t *testing.T) {
	for name, target := range map[string]string{
		"note":     "/ap/objects/" + publicStatusID,
		"create":   "/ap/objects/" + publicStatusID + "/activity",
		"announce": "/ap/activities/" + announceID,
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t, accountDomain)
			rec := s.getSigned(t, target, acceptMastodon, pendingKeyID)
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "public, max-age=60" {
				t.Errorf("GET %s = %d %q, want 200 public", target, rec.Code, rec.Header().Get("Cache-Control"))
			}
			awaited, later := s.objects.keys()
			if len(awaited) != 0 {
				t.Errorf("GET %s waited for %v, want no wait", target, awaited)
			}
			if !slices.Equal(later, []string{pendingKeyID}) {
				t.Errorf("GET %s had %v fetched later, want %s", target, later, pendingKeyID)
			}
		})
	}
}

// TestObjectsForTheSignerWaitForAKey checks that a GET whose answer depends on the signer waits
// for a key that is not stored (AwaitKey): a followers-only note is served to the follower's
// server once its key resolves, and is not found when it does not.
func TestObjectsForTheSignerWaitForAKey(t *testing.T) {
	target := "/ap/objects/" + followersOnlyID
	for _, tc := range []struct {
		name, resolves string
		status         int
	}{
		{"key resolves", followerDomain, http.StatusOK},
		{"key does not resolve", "", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newServer(t, accountDomain)
			s.objects.awaitDomain = tc.resolves
			rec := s.getSigned(t, target, acceptMastodon, pendingKeyID)
			if rec.Code != tc.status {
				t.Errorf("GET %s = %d, want %d", target, rec.Code, tc.status)
			}
			if awaited, _ := s.objects.keys(); !slices.Equal(awaited, []string{pendingKeyID}) {
				t.Errorf("GET %s waited for %v, want %s", target, awaited, pendingKeyID)
			}
		})
	}

	t.Run("conversation", func(t *testing.T) {
		s := newServer(t, accountDomain)
		s.getSigned(t, "/ap/contexts/"+publicStatusID, acceptMastodon, pendingKeyID)
		if awaited, _ := s.objects.keys(); !slices.Equal(awaited, []string{pendingKeyID}) {
			t.Errorf("GET of a conversation waited for %v, want %s", awaited, pendingKeyID)
		}
	})
}

// TestAuthorizationsDoNotWaitForAKey checks that an interaction approval is served without
// waiting for a key that is not stored.
func TestAuthorizationsDoNotWaitForAKey(t *testing.T) {
	for _, kind := range []string{"quote", "reply"} {
		t.Run(kind, func(t *testing.T) {
			s := newServer(t, accountDomain)
			s.objects.authorizations = map[string]bool{publicStatusID: true}
			target := "/ap/" + kind + "_authorizations/" + publicStatusID
			rec := s.getSigned(t, target, acceptMastodon, pendingKeyID)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d %s, want 200", target, rec.Code, rec.Body)
			}
			if awaited, _ := s.objects.keys(); len(awaited) != 0 {
				t.Errorf("GET %s waited for %v, want no wait", target, awaited)
			}
		})
	}
}

// TestAuthorizedFetchRefusesAPendingKey checks that, with authorized fetch on, a request signed
// with a key that cannot be verified is still refused with 401 and Accept-Signature.
func TestAuthorizedFetchRefusesAPendingKey(t *testing.T) {
	for name, target := range map[string]string{
		"public note":         "/ap/objects/" + publicStatusID,
		"public create":       "/ap/objects/" + publicStatusID + "/activity",
		"followers-only note": "/ap/objects/" + followersOnlyID,
		"announce":            "/ap/activities/" + announceID,
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t, accountDomain)
			s.objects.authorizedFetch = true
			rec := s.getSigned(t, target, acceptMastodon, pendingKeyID)
			if rec.Code != http.StatusUnauthorized || rec.Header().Get("Accept-Signature") != `sig1=("@method" "@target-uri");created` {
				t.Errorf("GET %s = %d Accept-Signature %q, want 401 asking for a signature", target, rec.Code, rec.Header().Get("Accept-Signature"))
			}
		})
	}
}
