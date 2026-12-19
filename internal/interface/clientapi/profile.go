// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/content"
)

// ProblemTypeProfileRejected is the problem of a profile update that the hook local.profile refused.
const ProblemTypeProfileRejected = "/api/v1/problems/profile-rejected"

// Profiles changes the viewer's profile. *appaccount.Service implements it.
type Profiles interface {
	// UpdateProfile records a new profile revision; it fails with an error wrapping
	// account.ErrInvalidProfile for invalid content, and with appaccount.ErrProfileRejected for an
	// update that the decision hook local.profile refused.
	UpdateProfile(ctx context.Context, accountID string, in appaccount.ProfileUpdate) (appaccount.Actor, error)
}

// PostingPolicy reads what an account's restrictions let it post. *appcontent.Service
// implements it.
type PostingPolicy interface {
	PostingLimits(ctx context.Context, accountID string) (appcontent.PostingLimits, error)
}

// PostCounts reads how many posts an account has that are not deleted (the
// account_post_counters projection). *appcontent.Service implements it.
type PostCounts interface {
	PostCount(ctx context.Context, accountID string) (int64, error)
}

// newCredentialAccount presents the viewer's own actor as the CredentialAccount schema: the
// account with its follow counts and images (newProfile), the source of its profile, its
// posting limits, the count of its own posts and of its pending follow requests, when it last
// moved and from when it can move again, and the permissions of the user's roles.
func (s *Server) newCredentialAccount(ctx context.Context, userID string, a appaccount.Actor) (CredentialAccount, error) {
	base, err := s.newProfile(ctx, a)
	if err != nil {
		return CredentialAccount{}, err
	}
	posting, err := s.postingLimits(ctx, a.Account.ID)
	if err != nil {
		return CredentialAccount{}, err
	}
	permissions, err := s.permissions(ctx, userID)
	if err != nil {
		return CredentialAccount{}, err
	}
	statuses, err := s.postCount(ctx, a.Account.ID)
	if err != nil {
		return CredentialAccount{}, err
	}
	requests, err := s.o.Graph.FollowRequestCount(ctx, a.Account.ID)
	if err != nil {
		return CredentialAccount{}, fmt.Errorf("clientapi: follow request count of %s: %w", a.Account.ID, err)
	}
	lastMovedAt, canMoveAt, err := s.moveWait(ctx, a.Account.ID)
	if err != nil {
		return CredentialAccount{}, err
	}
	out := CredentialAccount{
		Id: base.Id, Username: base.Username, Acct: base.Acct, Domain: base.Domain, DisplayName: base.DisplayName,
		Note: base.Note, Uri: base.Uri, Url: base.Url, Moved: base.Moved, Locked: base.Locked, Bot: base.Bot, CreatedAt: base.CreatedAt, Fields: base.Fields, Emojis: base.Emojis,
		Badges: base.Badges,
		Avatar: base.Avatar, Header: base.Header,
		FollowersCount: base.FollowersCount, FollowingCount: base.FollowingCount,
		Source: AccountSource{Fields: []AccountFieldSource{}}, Posting: posting, Permissions: permissions,
		StatusesCount: statuses, FollowRequestsCount: requests, LastMovedAt: lastMovedAt, CanMoveAt: canMoveAt,
		// Without a profile, the owner has made no choice about the feed.
		FeedFollowsIndexable: true, FollowsVisibility: FollowsVisibilityPublic,
		AttributionDomains: []string{},
	}
	p := a.Profile
	if p == nil {
		return out, nil
	}
	out.Discoverable, out.Indexable, out.AiOptOut = p.Discoverable, p.Indexable, p.AIOptOut
	out.FeedEnabled, out.FeedFollowsIndexable = p.FeedEnabled(), p.FeedFollowsIndexable()
	out.FollowsVisibility = FollowsVisibility(p.FollowsVisibility.Normalize())
	out.AttributionDomains = append(out.AttributionDomains, p.AttributionDomains...)
	for i, f := range p.Fields {
		src := AccountFieldSource{Name: f.Name}
		if p.Source != nil && i < len(p.Source.FieldValues) {
			src.Value = p.Source.FieldValues[i]
		}
		out.Source.Fields = append(out.Source.Fields, src)
	}
	if p.Source != nil {
		out.Source.Note = p.Source.Note
	}
	if p.AvatarMediaID != "" {
		out.Source.AvatarMediaId = &p.AvatarMediaID
	}
	if p.HeaderMediaID != "" {
		out.Source.HeaderMediaId = &p.HeaderMediaID
	}
	return out, nil
}

// moveWait presents when accountID last moved and from when it can move again, each nil for
// none; without Options.Moves both are nil.
func (s *Server) moveWait(ctx context.Context, accountID string) (lastMovedAt, canMoveAt *time.Time, err error) {
	if s.o.Moves == nil {
		return nil, nil, nil
	}
	w, err := s.o.Moves.MoveWait(ctx, accountID)
	if err != nil {
		return nil, nil, fmt.Errorf("clientapi: the move wait of %s: %w", accountID, err)
	}
	return optionalTime(w.LastMovedAt), optionalTime(w.CanMoveAt), nil
}

// postCount presents the count of accountID's own posts; without Options.PostCounts it is 0.
func (s *Server) postCount(ctx context.Context, accountID string) (int64, error) {
	if s.o.PostCounts == nil {
		return 0, nil
	}
	n, err := s.o.PostCounts.PostCount(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("clientapi: post count of %s: %w", accountID, err)
	}
	return n, nil
}

// postingLimits presents the posting limits of accountID; without Options.Posting the account
// is unrestricted.
func (s *Server) postingLimits(ctx context.Context, accountID string) (PostingLimits, error) {
	none := content.AuthorRestrictions{}
	l := appcontent.PostingLimits{VisibilityCeiling: none.VisibilityCeiling(), Visibilities: content.PostingVisibilities(none)}
	if s.o.Posting != nil {
		var err error
		if l, err = s.o.Posting.PostingLimits(ctx, accountID); err != nil {
			return PostingLimits{}, fmt.Errorf("clientapi: posting limits of %s: %w", accountID, err)
		}
	}
	out := PostingLimits{VisibilityCeiling: Visibility(l.VisibilityCeiling), Visibilities: make([]Visibility, 0, len(l.Visibilities))}
	for _, v := range l.Visibilities {
		out.Visibilities = append(out.Visibilities, Visibility(v))
	}
	return out, nil
}

// UpdateAccountCredentials serves PATCH /api/v1/accounts/update_credentials: a new revision of
// the viewer's profile (FR-006).
func (s *Server) UpdateAccountCredentials(ctx context.Context, req UpdateAccountCredentialsRequestObject) (UpdateAccountCredentialsResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	in := appaccount.ProfileUpdate{}
	if b := req.Body; b != nil {
		in = appaccount.ProfileUpdate{
			DisplayName: b.DisplayName, Note: b.Note, AvatarMediaID: knownIDPtr(b.AvatarMediaId), HeaderMediaID: knownIDPtr(b.HeaderMediaId),
			Locked: b.Locked, Bot: b.Bot, Discoverable: b.Discoverable, Indexable: b.Indexable, AIOptOut: b.AiOptOut,
			FeedEnabled: b.FeedEnabled, AttributionDomains: b.AttributionDomains,
		}
		if b.Fields != nil {
			fields := make([]account.FieldSource, len(*b.Fields))
			for i, f := range *b.Fields {
				fields[i] = account.FieldSource{Name: f.Name, Value: f.Value}
			}
			in.Fields = &fields
		}
		if b.FollowsVisibility != nil {
			fv, ok := account.ParseFollowsVisibility(string(*b.FollowsVisibility))
			if !ok {
				return UpdateAccountCredentialsdefaultApplicationProblemPlusJSONResponse(s.unprocessableValue(ctx, "follows_visibility")), nil
			}
			in.FollowsVisibility = &fv
		}
	}
	a, err := s.o.Profiles.UpdateProfile(ctx, v.AccountID, in)
	var invalid *account.ProfileError
	if errors.As(err, &invalid) {
		return UpdateAccountCredentialsdefaultApplicationProblemPlusJSONResponse(
			s.fieldProblem(ctx, profileField(invalid), s.profileProblemDetail(ctx, invalid))), nil
	}
	if errors.Is(err, appaccount.ErrProfileRejected) {
		// An update that local.profile refused: fixed text that holds nothing of the plugin's
		// answer, with no decision to appeal, since the profile stays as it was (ADR-0147 §2, §12).
		l := s.Localizer(ctx)
		body, headers := s.NewProblem(ctx, http.StatusUnprocessableEntity, ProblemTypeProfileRejected,
			l.ServerErrorsProfileRejected(), l.ServerErrorsProfileRejectedDetail())
		return UpdateAccountCredentialsdefaultApplicationProblemPlusJSONResponse{
			Body: body, Headers: headers, StatusCode: http.StatusUnprocessableEntity,
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clientapi: update the profile of %s: %w", v.AccountID, err)
	}
	body, err := s.newCredentialAccount(ctx, v.UserID, a)
	if err != nil {
		return nil, err
	}
	cache := cacheNoStore
	return UpdateAccountCredentials200JSONResponse{
		Body:    body,
		Headers: UpdateAccountCredentials200ResponseHeaders{CacheControl: &cache},
	}, nil
}

// profileProperties are the request properties of the parts of a profile.
var profileProperties = map[account.ProfileProperty]string{
	account.PropertyDisplayName: "display_name",
	account.PropertyNote:        "note",
	account.PropertyFields:      "fields",
	account.PropertyFieldName:   "fields[].name",
	account.PropertyFieldValue:  "fields[].value",
	account.PropertyAvatar:      "avatar_media_id",
	account.PropertyHeader:      "header_media_id",

	account.PropertyAttributionDomains: "attribution_domains",
}

// profileField names the member of the request that e is about: the entry itself for an
// attribution domain that is refused.
func profileField(e *account.ProfileError) string {
	if e.Property == account.PropertyAttributionDomains && e.Problem == account.ProblemInvalid {
		return fmt.Sprintf("%s[%d]", profileProperties[e.Property], e.Index)
	}
	return profileProperties[e.Property]
}

// maxQuotedEntry is how many characters of a refused entry a problem quotes: more than a domain
// name can have.
const maxQuotedEntry = 255

// quotedEntry returns the start of a refused entry for a problem to quote.
func quotedEntry(s string) string {
	if r := []rune(s); len(r) > maxQuotedEntry {
		return string(r[:maxQuotedEntry]) + "…"
	}
	return s
}

// profileProblemDetail says what is wrong with the value of the property of e, without naming it.
func (s *Server) profileProblemDetail(ctx context.Context, e *account.ProfileError) string {
	l := s.Localizer(ctx)
	switch {
	case e.Problem == account.ProblemTooLong:
		return l.ServerErrorsTooLong(e.Max)
	case e.Problem == account.ProblemTooMany:
		return l.ServerErrorsTooMany(e.Max)
	case e.Property == account.PropertyAvatar || e.Property == account.PropertyHeader:
		return l.ServerErrorsUnusableImage()
	case e.Property == account.PropertyAttributionDomains && e.Value != "":
		return l.ServerErrorsAttributionDomainInvalid(quotedEntry(e.Value))
	}
	return l.ServerErrorsInvalidValue()
}
