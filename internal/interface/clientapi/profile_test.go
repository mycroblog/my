// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

const avatarID = "01890a5d-ac96-774b-bcce-b302099a80aa"

// fakeProfiles applies a profile update to a copy of an actor, or fails with err.
type fakeProfiles struct {
	actor appaccount.Actor
	got   []appaccount.ProfileUpdate
	err   error
}

func (f *fakeProfiles) UpdateProfile(_ context.Context, _ string, in appaccount.ProfileUpdate) (appaccount.Actor, error) {
	f.got = append(f.got, in)
	if f.err != nil {
		return appaccount.Actor{}, f.err
	}
	a := f.actor
	p := *a.Profile
	p.Seq++
	if in.DisplayName != nil {
		p.DisplayName = *in.DisplayName
	}
	if in.Note != nil {
		p.NoteHTML = "<p>" + *in.Note + "</p>"
		p.Source = &account.ProfileSource{Note: *in.Note}
	}
	if in.AvatarMediaID != nil {
		p.AvatarMediaID = *in.AvatarMediaID
	}
	if in.Fields != nil {
		p.Fields, p.Source.FieldValues = nil, nil
		for i, fs := range *in.Fields {
			p.Fields = append(p.Fields, account.ProfileField{Position: i, Name: fs.Name, ValueHTML: "<p>" + fs.Value + "</p>"})
			p.Source.FieldValues = append(p.Source.FieldValues, fs.Value)
		}
	}
	if in.AttributionDomains != nil {
		p.AttributionDomains = *in.AttributionDomains
	}
	a.Profile = &p
	f.actor = a
	return a, nil
}

// profileMedia returns a fakeMedia holding avatarID, a processed image that alice uploaded.
func profileMedia() *fakeMedia {
	f := newFakeMedia()
	f.files[avatarID] = appcontent.Media{File: content.MediaFile{ID: avatarID, OwnerAccountID: aliceAccountID, Origin: content.MediaOriginUpload}}
	f.process(avatarID, content.MediaReady)
	return f
}

// sendJSON sends a request with a JSON body, which must conform to the spec unless it contains
// "invalid-on-purpose". An empty body is sent without a Content-Type, as a request with no body.
func (e *authEnv) sendJSON(t *testing.T, method, path, token, body string) *http.Response {
	t.Helper()
	newRequest := func() *http.Request {
		req := httptest.NewRequest(method, clientapi.BasePath+path, strings.NewReader(body))
		req.RemoteAddr = "192.0.2.1:1234"
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Accept-Language", "en")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return req
	}
	if !strings.Contains(body, "invalid-on-purpose") {
		e.spec.ValidateRequest(t, newRequest())
	}
	return e.spec.Serve(t, e.h, newRequest())
}

func aliceProfile() *account.ProfileRevision {
	return &account.ProfileRevision{
		Seq: 3, DisplayName: "Alice", NoteHTML: "<p>hi</p>", Locked: true, Discoverable: true,
		AvatarMediaID: avatarID,
		Fields:        []account.ProfileField{{Name: "web", ValueHTML: `<p><a href="https://alice.example">alice.example</a></p>`}},
		Source:        &account.ProfileSource{Note: "hi", FieldValues: []string{"https://alice.example"}},
	}
}

func TestVerifyAccountCredentialsHasTheSource(t *testing.T) {
	e := newAuthEnv(t, func(o *clientapi.Options) {
		alice := o.Accounts.(fakeAccounts)[aliceAccountID]
		alice.Profile = aliceProfile()
		o.Accounts = fakeAccounts{aliceAccountID: alice}
		o.Media = profileMedia()
	})
	res := e.get(t, "/accounts/verify_credentials", map[string]string{"Authorization": "Bearer read"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var got clientapi.CredentialAccount
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	avatar, mediaID, followers, following := processedVariants(avatarID), avatarID, 2, 1
	want := clientapi.CredentialAccount{
		Id: aliceAccountID, Username: "alice", Acct: "alice", Domain: "social.example", DisplayName: "Alice", Note: "<p>hi</p>",
		Uri: "https://social.example/ap/actors/" + aliceAccountID, Url: "https://social.example/@alice", Locked: true, Discoverable: true, FeedFollowsIndexable: true, FollowsVisibility: clientapi.FollowsVisibilityPublic, CreatedAt: createdAt, Avatar: &avatar,
		FollowersCount: &followers, FollowingCount: &following, Emojis: []clientapi.CustomEmoji{}, Badges: []clientapi.AccountBadge{},
		Fields: []clientapi.ProfileField{{Name: "web", Value: `<p><a href="https://alice.example">alice.example</a></p>`}},
		Source: clientapi.AccountSource{
			Note: "hi", Fields: []clientapi.AccountFieldSource{{Name: "web", Value: "https://alice.example"}}, AvatarMediaId: &mediaID,
		},
		Posting: clientapi.PostingLimits{
			VisibilityCeiling: clientapi.VisibilityPublic,
			Visibilities: []clientapi.Visibility{
				clientapi.VisibilityPublic, clientapi.VisibilityLocal, clientapi.VisibilityUnlisted, clientapi.VisibilityPrivate, clientapi.VisibilityDirect,
			},
		},
		Permissions: []clientapi.Permission{}, FollowRequestsCount: 3, AttributionDomains: []string{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("account = %+v, want %+v", got, want)
	}
}

// fakePosting answers the posting limits of a silenced account (ADR-0058 §11), or err.
type fakePosting struct{ err error }

func (f fakePosting) PostingLimits(_ context.Context, accountID string) (appcontent.PostingLimits, error) {
	if f.err != nil {
		return appcontent.PostingLimits{}, f.err
	}
	if accountID != aliceAccountID {
		return appcontent.PostingLimits{}, errors.New("unexpected account " + accountID)
	}
	silenced := content.AuthorRestrictions{VisibilityCeilingPrivate: true}
	return appcontent.PostingLimits{VisibilityCeiling: silenced.VisibilityCeiling(), Visibilities: content.PostingVisibilities(silenced)}, nil
}

func TestCredentialAccountHasThePostingLimits(t *testing.T) {
	e := newAuthEnv(t, func(o *clientapi.Options) { o.Posting = fakePosting{} })
	res := e.get(t, "/accounts/verify_credentials", map[string]string{"Authorization": "Bearer read"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var got clientapi.CredentialAccount
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := clientapi.PostingLimits{
		VisibilityCeiling: clientapi.VisibilityPrivate,
		Visibilities:      []clientapi.Visibility{clientapi.VisibilityPrivate, clientapi.VisibilityDirect},
	}
	if !reflect.DeepEqual(got.Posting, want) {
		t.Errorf("posting = %+v, want %+v", got.Posting, want)
	}

	failing := newAuthEnv(t, func(o *clientapi.Options) { o.Posting = fakePosting{err: errors.New("store down")} })
	if res := failing.get(t, "/accounts/verify_credentials", map[string]string{"Authorization": "Bearer read"}); res.StatusCode != http.StatusInternalServerError {
		t.Errorf("status with a failing policy = %d, want 500", res.StatusCode)
	}
}

// fakePostCounts answers the post count of alice, or err.
type fakePostCounts struct {
	n   int64
	err error
}

func (f fakePostCounts) PostCount(_ context.Context, accountID string) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	if accountID != aliceAccountID {
		return 0, errors.New("unexpected account " + accountID)
	}
	return f.n, nil
}

func TestCredentialAccountHasThePostCount(t *testing.T) {
	e := newAuthEnv(t, func(o *clientapi.Options) { o.PostCounts = fakePostCounts{n: 3} })
	res := e.get(t, "/accounts/verify_credentials", map[string]string{"Authorization": "Bearer read"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var got clientapi.CredentialAccount
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.StatusesCount != 3 {
		t.Errorf("statuses_count = %d, want 3", got.StatusesCount)
	}

	failing := newAuthEnv(t, func(o *clientapi.Options) { o.PostCounts = fakePostCounts{err: errors.New("store down")} })
	if res := failing.get(t, "/accounts/verify_credentials", map[string]string{"Authorization": "Bearer read"}); res.StatusCode != http.StatusInternalServerError {
		t.Errorf("status with a failing count = %d, want 500", res.StatusCode)
	}
}

func TestUpdateAccountCredentials(t *testing.T) {
	profiles := &fakeProfiles{}
	e := newAuthEnv(t, func(o *clientapi.Options) {
		alice := o.Accounts.(fakeAccounts)[aliceAccountID]
		alice.Profile = aliceProfile()
		profiles.actor = alice
		o.Profiles = profiles
		o.Media = profileMedia()
	})
	res := e.sendJSON(t, http.MethodPatch, "/accounts/update_credentials", "write",
		`{"display_name":"Alice A.","note":"hello","fields":[{"name":"pronouns","value":"she/her"}],"bot":true,"feed_enabled":false}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	var got clientapi.CredentialAccount
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.DisplayName != "Alice A." || got.Note != "<p>hello</p>" || got.Source.Note != "hello" ||
		len(got.Fields) != 1 || got.Fields[0].Name != "pronouns" || got.Source.Fields[0].Value != "she/her" {
		t.Errorf("account = %+v, want the new profile", got)
	}
	if len(profiles.got) != 1 {
		t.Fatalf("UpdateProfile called %d times", len(profiles.got))
	}
	in := profiles.got[0]
	if in.Bot == nil || !*in.Bot || in.FeedEnabled == nil || *in.FeedEnabled || in.Locked != nil || in.Indexable != nil || in.AvatarMediaID != nil || in.Fields == nil {
		t.Errorf("update = %+v, want only the sent properties", in)
	}

	// write:accounts is needed; read and follow do not grant it.
	for _, token := range []string{"read", "follow-push"} {
		if res := e.sendJSON(t, http.MethodPatch, "/accounts/update_credentials", token, `{}`); res.StatusCode != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", token, res.StatusCode)
		}
	}
	if res := e.sendJSON(t, http.MethodPatch, "/accounts/update_credentials", "", `{}`); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("anonymous: status = %d, want 401", res.StatusCode)
	}
}

// TestUpdateAttributionDomains checks attribution_domains of the account's own profile: a list
// replaces it, an empty one clears it, and leaving it out sends no change.
func TestUpdateAttributionDomains(t *testing.T) {
	profiles := &fakeProfiles{}
	e := newAuthEnv(t, func(o *clientapi.Options) {
		alice := o.Accounts.(fakeAccounts)[aliceAccountID]
		alice.Profile = aliceProfile()
		profiles.actor = alice
		o.Profiles = profiles
		o.Media = profileMedia()
	})
	two := []string{"blog.example", "www.example.com"}
	for _, tt := range []struct {
		body string
		sent *[]string
		want []string
	}{
		{`{"attribution_domains":["blog.example","www.example.com"]}`, &two, two},
		{`{"display_name":"Alice A."}`, nil, two},
		{`{"attribution_domains":[]}`, &[]string{}, []string{}},
	} {
		res := e.sendJSON(t, http.MethodPatch, "/accounts/update_credentials", "write", tt.body)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", tt.body, res.StatusCode)
		}
		var got clientapi.CredentialAccount
		if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.AttributionDomains, tt.want) {
			t.Errorf("%s: attribution_domains = %#v, want %#v", tt.body, got.AttributionDomains, tt.want)
		}
		if in := profiles.got[len(profiles.got)-1]; !reflect.DeepEqual(in.AttributionDomains, tt.sent) {
			t.Errorf("%s: update = %+v, want the domains %v", tt.body, in, tt.sent)
		}
	}
}

// TestUpdateAttributionDomainsProblems checks that a refused entry is named by its place in field
// and by its text in the detail, in the user's language, and that too many domains are refused as
// a whole.
func TestUpdateAttributionDomainsProblems(t *testing.T) {
	profiles := &fakeProfiles{}
	e := newAuthEnv(t, func(o *clientapi.Options) { o.Profiles = profiles })
	for _, tt := range []struct {
		err             *account.ProfileError
		field, inDetail string
	}{
		{&account.ProfileError{Property: account.PropertyAttributionDomains, Problem: account.ProblemInvalid, Index: 1, Value: "192.0.2.1"}, "attribution_domains[1]", "192.0.2.1"},
		{&account.ProfileError{Property: account.PropertyAttributionDomains, Problem: account.ProblemInvalid, Value: "localhost"}, "attribution_domains[0]", "localhost"},
		{&account.ProfileError{Property: account.PropertyAttributionDomains, Problem: account.ProblemTooMany, Max: 100}, "attribution_domains", "100"},
	} {
		profiles.err = tt.err
		res := e.sendJSON(t, http.MethodPatch, "/accounts/update_credentials", "write", `{"attribution_domains":["blog.example"]}`)
		if lang := res.Header.Get("Content-Language"); res.StatusCode != http.StatusUnprocessableEntity || lang != "ja" {
			t.Fatalf("%v: status = %d in %q, want 422 in alice's ja", tt.err, res.StatusCode, lang)
		}
		if p := decodeProblem(t, res); p.Field == nil || *p.Field != tt.field || p.Detail == nil || !strings.Contains(*p.Detail, tt.inDetail) {
			t.Errorf("%v: problem = %+v (detail %v, field %v), want %q on %s", tt.err, p, p.Detail, p.Field, tt.inDetail, tt.field)
		}
	}
}

func TestUpdateAccountCredentialsProblems(t *testing.T) {
	profiles := &fakeProfiles{}
	e := newAuthEnv(t, func(o *clientapi.Options) { o.Profiles = profiles })
	for _, tt := range []struct {
		err                   error
		wantField, wantDetail string
	}{
		// alice's locale is ja.
		{&account.ProfileError{Property: account.PropertyDisplayName, Problem: account.ProblemTooLong, Max: 30},
			"display_name", "30 文字以内にしてください。"},
		{&account.ProfileError{Property: account.PropertyFields, Problem: account.ProblemTooMany, Max: 4},
			"fields", "4 個までにしてください。"},
		{&account.ProfileError{Property: account.PropertyFieldName, Problem: account.ProblemInvalid},
			"fields[].name", "正しくない値です。入力した内容を確かめてください。"},
		{&account.ProfileError{Property: account.PropertyAvatar, Problem: account.ProblemInvalid},
			"avatar_media_id", "自分でアップロードして処理が終わった画像を選んでください。"},
	} {
		profiles.err = tt.err
		res := e.sendJSON(t, http.MethodPatch, "/accounts/update_credentials", "write", `{"display_name":"x"}`)
		if res.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%v: status = %d, want 422", tt.err, res.StatusCode)
		}
		if lang := res.Header.Get("Content-Language"); lang != "ja" {
			t.Errorf("%v: Content-Language = %q, want ja", tt.err, lang)
		}
		if p := decodeProblem(t, res); p.Detail == nil || *p.Detail != tt.wantDetail || p.Field == nil || *p.Field != tt.wantField ||
			p.Type != clientapi.ProblemTypeBlank {
			t.Errorf("%v: problem = %+v (detail %v, field %v), want %q on %s", tt.err, p, p.Detail, p.Field, tt.wantDetail, tt.wantField)
		}
	}
	// A body that is not JSON is a 400.
	if res := e.sendJSON(t, http.MethodPatch, "/accounts/update_credentials", "write", `invalid-on-purpose`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("malformed body = %d, want 400", res.StatusCode)
	}
}
