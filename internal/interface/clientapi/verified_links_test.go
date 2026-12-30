// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

// fakeVerifiedLinks holds the verified links of each account and the accounts asked about.
type fakeVerifiedLinks struct {
	links map[string]map[string]time.Time
	asked []string
}

func (f *fakeVerifiedLinks) VerifiedLinks(_ context.Context, _ uow.Tx, ids []string) (map[string]map[string]time.Time, error) {
	f.asked = append(f.asked, ids...)
	return f.links, nil
}

// TestProfileFieldsSayWhenTheirLinkWasVerified checks verified_at: on the field of a verified link alone, and
// read only for a profile with a link that can be verified.
func TestProfileFieldsSayWhenTheirLinkWasVerified(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	f := &fakeVerifiedLinks{links: map[string]map[string]time.Time{aliceAccountID: {"https://a.example": at}}}
	fields := []account.ProfileField{
		{Name: "Site", ValueHTML: `<p><a href="https://a.example">a.example</a></p>`},
		{Name: "Blog", ValueHTML: `<p><a href="https://b.example">b.example</a></p>`},
		{Name: "Pronouns", ValueHTML: `<p>she/her</p>`},
	}
	read := func(fields []account.ProfileField) []clientapi.ProfileField {
		t.Helper()
		e := newAuthEnv(t, func(o *clientapi.Options) {
			o.VerifiedLinks = f
			accounts := o.Accounts.(fakeAccounts)
			a := accounts[aliceAccountID]
			p := account.ProfileRevision{}
			if a.Profile != nil {
				p = *a.Profile
			}
			p.Fields = fields
			a.Profile = &p
			accounts[aliceAccountID] = a
		})
		var got clientapi.Account
		if err := json.NewDecoder(e.get(t, "/accounts/"+aliceAccountID, nil).Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		return got.Fields
	}
	got := read(fields)
	if len(got) != 3 || got[0].VerifiedAt == nil || !got[0].VerifiedAt.Equal(at) || got[1].VerifiedAt != nil || got[2].VerifiedAt != nil {
		t.Errorf("fields = %+v, want verified_at on the first alone", got)
	}
	if !slices.Equal(f.asked, []string{aliceAccountID}) {
		t.Errorf("asked about %q, want alice once", f.asked)
	}
	f.asked = nil
	if read(fields[2:]); len(f.asked) != 0 {
		t.Errorf("a profile without links asked about %q, want none", f.asked)
	}
}
