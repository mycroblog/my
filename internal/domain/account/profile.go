// SPDX-License-Identifier: AGPL-3.0-only

package account

import (
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"
)

// ProfileRevision is one version of an account's profile. Seq starts at 1 and grows by one
// per revision of the same account; the revision with the highest Seq is current.
type ProfileRevision struct {
	ID           string
	AccountID    string
	Seq          int
	DisplayName  string
	NoteHTML     string
	Locked       bool
	Bot          bool
	Discoverable bool
	Indexable    bool
	// AIOptOut denies the training and use by AI of the account's pages (FR-412, ADR-0057); it
	// only narrows what the instance states, and remote profiles never have it.
	AIOptOut bool
	// Feed is whether the account's Atom feed is served (FR-213); remote profiles keep the zero
	// value, which follows Indexable.
	Feed FeedSetting
	// FollowsVisibility is who may read the account's follows and followers lists (FR-311);
	// remote profiles keep the zero value, which is public.
	FollowsVisibility FollowsVisibility
	AvatarMediaID     string // "" when there is no avatar
	HeaderMediaID     string // "" when there is no header image
	RevisedAt         time.Time
	Fields            []ProfileField
	// EmojiIDs are the custom emoji of the display name, note, and fields (ADR-0051), sorted;
	// they are the content module's custom_emojis rows.
	EmojiIDs []string
	// AttributionDomains are the websites whose pages may credit a local account with
	// fediverse:creator, with their subdomains (FEP-2345, ADR-0062 §5), as
	// NormalizeAttributionDomains returns them; remote profiles never have any.
	AttributionDomains []string
	// Source is what the owner typed, nil for a revision without one (remote profiles).
	Source *ProfileSource
	// Remote is where a remote revision came from, nil for a local one.
	Remote *RemoteProfileSource
}

// SameContent reports whether r and o present the same profile: everything but their
// identity, Seq, time, and sources.
func (r ProfileRevision) SameContent(o ProfileRevision) bool {
	if r.DisplayName != o.DisplayName || r.NoteHTML != o.NoteHTML || r.Locked != o.Locked || r.Bot != o.Bot ||
		r.Discoverable != o.Discoverable || r.Indexable != o.Indexable || r.AIOptOut != o.AIOptOut || r.Feed.Normalize() != o.Feed.Normalize() ||
		r.FollowsVisibility.Normalize() != o.FollowsVisibility.Normalize() ||
		r.AvatarMediaID != o.AvatarMediaID || r.HeaderMediaID != o.HeaderMediaID || len(r.Fields) != len(o.Fields) ||
		!slices.Equal(r.EmojiIDs, o.EmojiIDs) || !slices.Equal(r.AttributionDomains, o.AttributionDomains) {
		return false
	}
	for i, f := range r.Fields {
		g := o.Fields[i]
		if f.Position != g.Position || f.Name != g.Name || f.ValueHTML != g.ValueHTML {
			return false
		}
	}
	return true
}

// FeedSetting is the owner's choice about the Atom feed of a local account (FR-213): to follow
// indexable, which the zero value and FeedFollowIndexable mean, or to serve it or not whatever
// indexable says. The choice is kept apart from indexable, so that changing indexable later does
// not override an explicit choice.
type FeedSetting string

// Feed settings (account_profile_revisions.feed).
const (
	FeedFollowIndexable FeedSetting = "follow_indexable"
	FeedEnabled         FeedSetting = "enabled"
	FeedDisabled        FeedSetting = "disabled"
)

// Normalize returns s, or FeedFollowIndexable for the zero value or an unknown value.
func (s FeedSetting) Normalize() FeedSetting {
	switch s {
	case FeedEnabled, FeedDisabled:
		return s
	}
	return FeedFollowIndexable
}

// FeedSettingOf returns the explicit choice to serve the feed (true) or not (false).
func FeedSettingOf(enabled bool) FeedSetting {
	if enabled {
		return FeedEnabled
	}
	return FeedDisabled
}

// FeedEnabled reports whether the owner lets the account's Atom feed be served: the explicit
// choice, or indexable when there is none. The account's restrictions and move decide too (the
// content module's feeds).
func (r ProfileRevision) FeedEnabled() bool {
	switch r.Feed.Normalize() {
	case FeedEnabled:
		return true
	case FeedDisabled:
		return false
	}
	return r.Indexable
}

// FeedFollowsIndexable reports whether the owner has made no explicit choice about the feed.
func (r ProfileRevision) FeedFollowsIndexable() bool {
	return r.Feed.Normalize() == FeedFollowIndexable
}

// FollowsVisibility is who may read the follows and followers lists of a local account
// (FR-311): everyone, the account's approved followers, or the owner alone. The counts of the
// lists stay visible to everyone whatever it is.
type FollowsVisibility string

// Visibilities of the follows and followers lists (account_profile_revisions.follows_visibility).
const (
	FollowsPublic    FollowsVisibility = "public"
	FollowsFollowers FollowsVisibility = "followers"
	FollowsPrivate   FollowsVisibility = "private"
)

// ParseFollowsVisibility returns the visibility named s, false for an unknown name.
func ParseFollowsVisibility(s string) (FollowsVisibility, bool) {
	switch v := FollowsVisibility(s); v {
	case FollowsPublic, FollowsFollowers, FollowsPrivate:
		return v, true
	}
	return "", false
}

// Normalize returns v, or FollowsPublic for the zero value or an unknown value.
func (v FollowsVisibility) Normalize() FollowsVisibility {
	switch v {
	case FollowsFollowers, FollowsPrivate:
		return v
	}
	return FollowsPublic
}

// FollowsReadable reports whether a viewer may read the follows and followers lists of the
// account whose lists have visibility v: the owner always, an approved follower of the account
// unless v is FollowsPrivate, and anyone else only when v is FollowsPublic. Every reader of the
// lists (the client API, the ActivityPub collections) decides with it.
func (v FollowsVisibility) FollowsReadable(owner, approvedFollower bool) bool {
	switch v.Normalize() {
	case FollowsPrivate:
		return owner
	case FollowsFollowers:
		return owner || approvedFollower
	}
	return true
}

// ProfileField is one metadata field of a profile revision (FR-006), ordered by Position.
type ProfileField struct {
	Position  int
	Name      string
	ValueHTML string
}

// ProfileSource is what the owner of a local profile typed, from which the server rendered
// NoteHTML and the ValueHTML of the fields (account_profile_revision_sources and
// account_profile_field_sources).
type ProfileSource struct {
	Note string
	// FieldValues are the typed values of the revision's Fields, by position.
	FieldValues []string
}

// ProfileHead points at the current revision of an account's profile
// (the account_profile_heads projection).
type ProfileHead struct {
	AccountID  string
	RevisionID string
	Seq        int
}

// Supersedes reports whether revision r should replace the current head h,
// which is the zero value when the account has no head yet.
func (r ProfileRevision) Supersedes(h ProfileHead) bool {
	return h.RevisionID == "" || r.Seq > h.Seq
}

// Limits of a local profile, in characters (the same limits as Mastodon).
const (
	MaxDisplayNameLength = 30
	MaxNoteLength        = 500
	MaxProfileFields     = 4
	MaxFieldNameLength   = 255
	MaxFieldValueLength  = 255
)

// ErrInvalidProfile reports profile content that a local profile may not have; errors that
// wrap it are *ProfileError.
var ErrInvalidProfile = errors.New("invalid profile")

// ProfileProperty names the part of a profile that a ProfileError is about.
type ProfileProperty string

// Profile properties.
const (
	PropertyDisplayName ProfileProperty = "display_name"
	PropertyNote        ProfileProperty = "note"
	PropertyFields      ProfileProperty = "fields"
	PropertyFieldName   ProfileProperty = "field_name"
	PropertyFieldValue  ProfileProperty = "field_value"
	PropertyAvatar      ProfileProperty = "avatar"
	PropertyHeader      ProfileProperty = "header"
	// PropertyAttributionDomains is the list of NormalizeAttributionDomains.
	PropertyAttributionDomains ProfileProperty = "attribution_domains"
)

// ProfileProblem says what is wrong with a profile property.
type ProfileProblem string

// Profile problems.
const (
	// ProblemTooLong is text longer than Max characters.
	ProblemTooLong ProfileProblem = "too_long"
	// ProblemTooMany is more than Max fields or attribution domains.
	ProblemTooMany ProfileProblem = "too_many"
	// ProblemInvalid is text that is not valid UTF-8 or contains a control character that the
	// property does not allow, an image that the account cannot use, or an attribution domain
	// that is not a domain name.
	ProblemInvalid ProfileProblem = "invalid"
)

// ProfileError is an invalid property of a new local profile revision. It wraps
// ErrInvalidProfile.
type ProfileError struct {
	Property ProfileProperty
	Problem  ProfileProblem
	// Max is the limit of ProblemTooLong and ProblemTooMany.
	Max int
	// Index and Value are the place and the text, as typed, of the attribution domain that
	// ProblemInvalid refuses.
	Index int
	Value string
}

func (e *ProfileError) Error() string {
	if e.Max > 0 {
		return fmt.Sprintf("%s: %s is %s (at most %d)", ErrInvalidProfile, e.Property, e.Problem, e.Max)
	}
	return fmt.Sprintf("%s: %s is %s", ErrInvalidProfile, e.Property, e.Problem)
}

// Unwrap returns ErrInvalidProfile.
func (e *ProfileError) Unwrap() error { return ErrInvalidProfile }

// ProfileText is the text of a local profile as its owner typed it.
type ProfileText struct {
	DisplayName string
	Note        string
	Fields      []FieldSource
}

// FieldSource is a metadata field as its owner typed it.
type FieldSource struct {
	Name  string
	Value string
}

// ValidateProfileText checks the typed text of a local profile against the limits above. The
// display name and field names are single lines; the note and field values may have line
// breaks and tabs. No text may contain other control characters.
func ValidateProfileText(p ProfileText) error {
	if err := checkProfileText(PropertyDisplayName, p.DisplayName, MaxDisplayNameLength, false); err != nil {
		return err
	}
	if err := checkProfileText(PropertyNote, p.Note, MaxNoteLength, true); err != nil {
		return err
	}
	if len(p.Fields) > MaxProfileFields {
		return &ProfileError{Property: PropertyFields, Problem: ProblemTooMany, Max: MaxProfileFields}
	}
	for _, f := range p.Fields {
		if err := checkProfileText(PropertyFieldName, f.Name, MaxFieldNameLength, false); err != nil {
			return err
		}
		if err := checkProfileText(PropertyFieldValue, f.Value, MaxFieldValueLength, true); err != nil {
			return err
		}
	}
	return nil
}

func checkProfileText(prop ProfileProperty, s string, maxLen int, multiline bool) error {
	if !utf8.ValidString(s) {
		return &ProfileError{Property: prop, Problem: ProblemInvalid}
	}
	for _, r := range s {
		if unicode.IsControl(r) && (!multiline || (r != '\n' && r != '\r' && r != '\t')) {
			return &ProfileError{Property: prop, Problem: ProblemInvalid}
		}
	}
	if utf8.RuneCountInString(s) > maxLen {
		return &ProfileError{Property: prop, Problem: ProblemTooLong, Max: maxLen}
	}
	return nil
}
