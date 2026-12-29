// SPDX-License-Identifier: AGPL-3.0-only

package voice

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/voice"
)

// The errors of the room use cases.
var (
	// ErrDisabled reports that the voice chat is off (ADR-0100 §2): the API answers 404.
	ErrDisabled = errors.New("voice: the voice chat is off")
	// ErrNotEligible reports an account that may not host a room (ADR-0100 §2).
	ErrNotEligible = errors.New("voice: the account may not host a room")
	// ErrNotHost reports an operation of the host by another participant.
	ErrNotHost = errors.New("voice: only the host may do this")
	// ErrRoomFull reports a room that holds as many people as its maximum allows, the smaller of
	// the host's and the operator's (ADR-0100 §3, §5).
	ErrRoomFull = errors.New("voice: the room is full")
	// ErrTooManyRooms reports that as many rooms are open as the operator allows.
	ErrTooManyRooms = errors.New("voice: too many rooms are open")
	// ErrHostingElsewhere reports a host of an open room who joins or opens another room: the
	// host leaves it first, choosing the next host or ending it (ADR-0100 §5, §6).
	ErrHostingElsewhere = errors.New("voice: the account hosts another room")
	// ErrHostMustChoose reports a host who leaves a room with participants without choosing
	// the next host or ending it (ADR-0100 §6).
	ErrHostMustChoose = errors.New("voice: the host chooses the next host or ends the room")
	// ErrInvalidNextHost reports a next host who is not an eligible participant of the room.
	ErrInvalidNextHost = errors.New("voice: the next host is not an eligible participant")
	// ErrConflict reports a change that raced another one of the same account; trying again
	// succeeds.
	ErrConflict = errors.New("voice: the room changed meanwhile")
	// ErrTransportUnavailable reports a transport that did not give the grant of a session.
	ErrTransportUnavailable = errors.New("voice: the transport is unavailable")
)

// Member is what the rooms read of an account (ADR-0100 §2, §4).
type Member struct {
	// Local reports a local account of a user, not the instance actor.
	Local bool
	// Active reports an account that is neither suspended nor deleted.
	Active bool
	// Limited reports that a moderator limited the account.
	Limited bool
	// MayStart reports that the roles of the account's user grant start_voice_rooms.
	MayStart bool
}

// Members reads the accounts for the rooms from the account, moderation, identity, and
// instance modules; the composition root implements it.
type Members interface {
	// Member returns the facts of an account; an unknown account is the zero Member.
	Member(ctx context.Context, accountID string) (Member, error)
	// EveryoneStarts reports the instance setting voice_room_starters = everyone.
	EveryoneStarts(ctx context.Context) (bool, error)
	// PublicSummary reports the instance setting voice_public_summary (ADR-0100 §9).
	PublicSummary(ctx context.Context) (bool, error)
}

// Relations reads the follows, blocks and mutes between accounts from the graph module; the
// composition root implements it. Follows count only when accepted.
type Relations interface {
	// Follows reports whether followerID follows followeeID.
	Follows(ctx context.Context, followerID, followeeID string) (bool, error)
	// Blocked reports a block, either way, between a and b.
	Blocked(ctx context.Context, a, b string) (bool, error)
	// Following returns which of ids accountID follows.
	Following(ctx context.Context, accountID string, ids []string) (map[string]bool, error)
	// BlockedAmong returns which of ids are in a block relation, either way, with accountID.
	BlockedAmong(ctx context.Context, accountID string, ids []string) (map[string]bool, error)
	// BlocksAmong returns, apart, which of ids accountID blocks and which block it.
	BlocksAmong(ctx context.Context, accountID string, ids []string) (blocks, blockedBy map[string]bool, err error)
	// MutedAmong returns which of ids accountID mutes now. A mute only shortens the list and marks
	// a room: it never decides who sees one (ADR-0100 §18).
	MutedAmong(ctx context.Context, accountID string, ids []string) (map[string]bool, error)
	// LocalFollowers returns a batch of the local accounts that follow accountID, newest follow
	// first, after the cursor before ("" for the newest), of at most limit followers read, and
	// the cursor of the next batch, "" after the last one.
	LocalFollowers(ctx context.Context, accountID, before string, limit int) (ids []string, next string, err error)
}

// Emojis reads the emoji of the reactions from the content module (ADR-0100 §10); the
// composition root implements it.
type Emojis interface {
	// ReactionEmoji returns the emoji that a local account reacts with: a Unicode emoji,
	// normalized, or the :shortcode: of an enabled custom emoji of this instance with its ID.
	// Any other fails with an error that wraps content.ErrInvalidReaction.
	ReactionEmoji(ctx context.Context, name string) (emoji, customEmojiID string, err error)
	// LocalEmoji returns the emoji of the icon of a room (FR-923), which a local account may use
	// as it reacts: a Unicode emoji, normalized, or the ID of an enabled custom emoji of this
	// instance whose image can be shown. Any other fails with an error that wraps
	// content.ErrInvalidReaction.
	LocalEmoji(ctx context.Context, name string) (unicode, customEmojiID string, err error)
	// CustomEmojis returns the custom emoji with an ID in ids that can be shown, keyed by ID
	// (content.MediaService.CustomEmojis): a disabled or deleted emoji is left out.
	CustomEmojis(ctx context.Context, ids []string) (map[string]content.CustomEmojiView, error)
}

// Config is how the operator runs the voice chat (ADR-0101 §1).
type Config struct {
	// Transport is the method of the voice setting, "" when it is off.
	Transport voice.Transport
	// Capacity is the operator's maximum of the people of a room (voice_max_participants), which
	// bounds the maximum that a host sets; 0 for no limit.
	Capacity int
	// MaxOpenRooms bounds the rooms open at once, 0 for no limit.
	MaxOpenRooms int
	// MaxRoomDuration bounds how long a room stays open, 0 for no limit.
	MaxRoomDuration time.Duration
}

// Deps are the dependencies of the Service.
type Deps struct {
	Repository Repository
	UnitOfWork uow.UnitOfWork
	// Outbox enqueues JobApply in the transaction of a change.
	Outbox queue.Outbox
	// FanOutSize is the keys of one job of a wide fan-out, queue.FanOutSize when 0. Tests set it.
	FanOutSize int
	Clock      kernel.Clock
	IDs        kernel.IDGenerator
	Heartbeats *Heartbeats
	// RateLimiter bounds the invitations (InvitationLimit), the signals (SignalLimit), and the
	// reactions (ReactionLimit); without one, the Service keeps the counters in the KeyValueStore
	// of Heartbeats.
	RateLimiter *kernel.RateLimiter
	// InvitationLimit overrides the package's limit of the same name when its Max is set.
	InvitationLimit kernel.Limit
	// Transport carries the audio of the rooms of Config.Transport; nil when the voice chat
	// is off.
	Transport Transport
	Members   Members
	Relations Relations
	// Streams carries the signals of the room streams (ADR-0101 §3) to every process; nil
	// sends none.
	Streams stream.Publisher
	// Emojis checks the emoji of the reactions and the icons of the rooms; nil allows the
	// Unicode emoji only.
	Emojis Emojis
	// Notifier creates the notifications of the rooms (ADR-0100 §8); nil notifies nobody.
	Notifier Notifier
	// Posts writes the start posts (ADR-0100 §9); nil refuses them with ErrNoStartPost.
	Posts Posts
	// SingleUser reads the instance setting single_user: a one-person server posts the start post
	// of a room of the local users as private (ADR-0152 §5). Nil leaves it off.
	SingleUser func(ctx context.Context) (bool, error)
	// Retention reads what the purge of the records of the participants keeps (ADR-0100
	// §13); nil purges nothing.
	Retention Retention
	// Host is the serving domain of the pages of the rooms, which the start posts link.
	Host   string
	Config Config
	Logger *slog.Logger
}

// Service runs the rooms (ADR-0100): opening them, their settings, joining and leaving them,
// the heartbeats of the participants, the hosts, the operations of the participants, the
// host, and the co-hosts, the invitations, and the ends of the rooms.
type Service struct {
	d Deps
	// snapshots shares the reads of a room among the room streams of this process, and
	// messages the messages for their sessions.
	snapshots *snapshots
	messages  *messages
}

// NewService returns the Service on d.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.RateLimiter == nil && d.Heartbeats != nil {
		d.RateLimiter = kernel.NewRateLimiter(d.Heartbeats.kv, d.Clock)
	}
	if d.InvitationLimit.Max == 0 {
		d.InvitationLimit = InvitationLimit
	}
	return &Service{d: d, snapshots: newSnapshots(), messages: newMessages()}
}

// Enabled reports whether the voice chat runs.
func (s *Service) Enabled() bool { return s.d.Config.Transport != "" && s.d.Transport != nil }

func (s *Service) enabled() error {
	if !s.Enabled() {
		return ErrDisabled
	}
	return nil
}

func (s *Service) now() time.Time { return kernel.Normalize(s.d.Clock.Now()) }

// RoomView is a room as its viewers see it: the room, its head and current settings, and its
// participants in the order they joined.
type RoomView struct {
	RoomRecord
	Participants []Participant
}

// Joined is a session of a participant who joined or opened a room: the room, the new
// session, and the grant of the transport (ADR-0101 §6).
type Joined struct {
	Room    RoomView
	Session string
	Grant   Grant
}

// SettingsInput are the settings of a new room as the host gives them. Hashtags are the names,
// with or without the #.
type SettingsInput struct {
	Name        string
	Description string
	Hashtags    []string
	Visibility  voice.Visibility
	Speakers    voice.Speakers
	// Icon is the emoji of the icon (FR-923): a Unicode emoji, or the shortcode of a custom
	// emoji of this instance with or without its colons; "" for none.
	Icon string
	// MaxParticipants is the host's maximum of the people in the room, from
	// voice.MinMaxParticipants to Config.Capacity; nil for none, which leaves the operator's.
	MaxParticipants *int
	// Post is the start post of Open, nil for none (ADR-0100 §9).
	Post *StartPost
}

// SettingsPatch changes the settings of a room; a nil field keeps its value.
type SettingsPatch struct {
	Name        *string
	Description *string
	Hashtags    *[]string
	Visibility  *voice.Visibility
	Speakers    *voice.Speakers
	// Icon replaces the icon as SettingsInput.Icon gives it; "" removes it.
	Icon *string
	// MaxParticipants replaces the host's maximum as SettingsInput.MaxParticipants gives it. A
	// maximum below the people in the room removes nobody (ADR-0100 §5).
	MaxParticipants *int
}

// settings returns the settings of in, with the icon that in names, the defaults for the empty
// visibility and speakers, validated.
func (s *Service) settings(ctx context.Context, in SettingsInput) (voice.Settings, error) {
	settings, err := in.settings()
	if err != nil {
		return voice.Settings{}, err
	}
	if settings.Icon, err = s.icon(ctx, in.Icon); err != nil {
		return voice.Settings{}, err
	}
	if err := s.checkMaxParticipants(in.MaxParticipants); err != nil {
		return voice.Settings{}, err
	}
	return settings, nil
}

// patched returns cur changed by p, with the icon that p names, validated.
func (s *Service) patched(ctx context.Context, cur voice.Settings, p SettingsPatch) (voice.Settings, error) {
	settings, err := p.apply(cur)
	if err != nil {
		return voice.Settings{}, err
	}
	settings.Icon = cur.Icon
	if p.Icon != nil {
		if settings.Icon, err = s.icon(ctx, *p.Icon); err != nil {
			return voice.Settings{}, err
		}
	}
	// Only a new maximum is bounded by the operator's: a room keeps the one it has after the
	// operator lowered theirs, and Capacity applies the operator's.
	if err := s.checkMaxParticipants(p.MaxParticipants); err != nil {
		return voice.Settings{}, err
	}
	return settings, nil
}

// checkMaxParticipants refuses a host's maximum above the operator's with a *voice.SettingsError
// of FieldMaxParticipants; Settings.Validate refuses one below voice.MinMaxParticipants.
func (s *Service) checkMaxParticipants(n *int) error {
	if n != nil && s.d.Config.Capacity > 0 && *n > s.d.Config.Capacity {
		return &voice.SettingsError{Field: voice.FieldMaxParticipants}
	}
	return nil
}

// MaxParticipants returns the operator's maximum of the people of a room, the bound of a host's
// maximum (ADR-0100 §3); 0 for no limit.
func (s *Service) MaxParticipants() int { return s.d.Config.Capacity }

// Capacity returns how many people the room of v holds now: the smaller of the host's maximum
// and the operator's (ADR-0100 §3, §5); 0 for no limit. A join at it fails with ErrRoomFull.
func (s *Service) Capacity(v RoomView) int { return v.Revision.Settings.Capacity(s.d.Config.Capacity) }

// icon returns the icon that name gives (SettingsInput.Icon), the zero Icon for ""; an emoji
// that a local account may not use fails with a *voice.SettingsError of FieldIcon.
func (s *Service) icon(ctx context.Context, name string) (voice.Icon, error) {
	if name == "" {
		return voice.Icon{}, nil
	}
	invalid := &voice.SettingsError{Field: voice.FieldIcon}
	var icon voice.Icon
	if s.d.Emojis != nil {
		u, id, err := s.d.Emojis.LocalEmoji(ctx, name)
		if errors.Is(err, content.ErrInvalidReaction) {
			return voice.Icon{}, invalid
		}
		if err != nil {
			return voice.Icon{}, err
		}
		icon = voice.Icon{Unicode: u, CustomEmojiID: id}
	} else {
		u, ok := content.NormalizeUnicodeEmoji(name)
		if !ok {
			return voice.Icon{}, invalid
		}
		icon = voice.Icon{Unicode: u}
	}
	if icon.IsZero() || len(icon.Unicode) > voice.MaxIconLength {
		return voice.Icon{}, invalid
	}
	return icon, nil
}

// IconView is the icon of a room as clients show it: a Unicode emoji, or a custom emoji of this
// instance with its image (Custom).
type IconView struct {
	Unicode string
	Custom  *content.CustomEmojiView
}

// Icons returns the icons of rooms that can be shown now, keyed by the icon: every Unicode
// emoji, and the custom emoji that are still enabled with an image. A room whose custom emoji
// was disabled or deleted shows no icon, as a reaction's emoji is read (ADR-0051).
func (s *Service) Icons(ctx context.Context, icons []voice.Icon) (map[voice.Icon]IconView, error) {
	out := make(map[voice.Icon]IconView, len(icons))
	var ids []string
	for _, i := range icons {
		switch {
		case i.CustomEmojiID != "":
			ids = append(ids, i.CustomEmojiID)
		case i.Unicode != "":
			out[i] = IconView{Unicode: i.Unicode}
		}
	}
	if len(ids) == 0 || s.d.Emojis == nil {
		return out, nil
	}
	emojis, err := s.d.Emojis.CustomEmojis(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if e, ok := emojis[id]; ok {
			out[voice.Icon{CustomEmojiID: id}] = IconView{Custom: &e}
		}
	}
	return out, nil
}

// settings returns the settings of in without the icon, the defaults for the empty visibility
// and speakers, validated.
func (in SettingsInput) settings() (voice.Settings, error) {
	s := voice.Settings{
		Name: in.Name, Description: normalizeLines(in.Description), Visibility: in.Visibility, Speakers: in.Speakers,
	}
	if in.MaxParticipants != nil {
		if s.MaxParticipants = *in.MaxParticipants; s.MaxParticipants == 0 {
			// 0 is no maximum in voice.Settings, not a maximum a host may give.
			return voice.Settings{}, &voice.SettingsError{Field: voice.FieldMaxParticipants}
		}
	}
	if s.Visibility == "" {
		s.Visibility = voice.DefaultVisibility
	}
	if s.Speakers == "" {
		s.Speakers = voice.DefaultSpeakers
	}
	tags, err := Hashtags(in.Hashtags)
	if err != nil {
		return voice.Settings{}, err
	}
	s.Hashtags = tags
	if err := s.Validate(Graphemes); err != nil {
		return voice.Settings{}, err
	}
	return s, nil
}

// apply returns cur changed by p without the icon, validated.
func (p SettingsPatch) apply(cur voice.Settings) (voice.Settings, error) {
	in := SettingsInput{Name: cur.Name, Description: cur.Description, Visibility: cur.Visibility, Speakers: cur.Speakers}
	if cur.MaxParticipants != 0 {
		in.MaxParticipants = &cur.MaxParticipants
	}
	for _, t := range cur.Hashtags {
		in.Hashtags = append(in.Hashtags, t.Name)
	}
	if p.Name != nil {
		in.Name = *p.Name
	}
	if p.Description != nil {
		in.Description = *p.Description
	}
	if p.Hashtags != nil {
		in.Hashtags = *p.Hashtags
	}
	if p.Visibility != nil {
		in.Visibility = *p.Visibility
	}
	if p.Speakers != nil {
		in.Speakers = *p.Speakers
	}
	if p.MaxParticipants != nil {
		in.MaxParticipants = p.MaxParticipants
	}
	if in.Visibility == "" || in.Speakers == "" {
		f := voice.FieldVisibility
		if in.Speakers == "" {
			f = voice.FieldSpeakers
		}
		return voice.Settings{}, &voice.SettingsError{Field: f}
	}
	return in.settings()
}

// normalizeLines turns the line breaks of s into "\n", as the text of a status (content.ParseText).
func normalizeLines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// NormalizeTag returns the hashtag name under which the rooms are filtered.
func NormalizeTag(name string) string { return content.NormalizeTag(strings.TrimPrefix(name, "#")) }

// view reads a room and its participants; ErrNotFound for an unknown room.
func (s *Service) view(ctx context.Context, roomID string) (RoomView, error) {
	rec, err := s.d.Repository.FindRoom(ctx, nil, roomID)
	if err != nil {
		return RoomView{}, err
	}
	ps, err := s.d.Repository.Participants(ctx, nil, roomID)
	if err != nil {
		return RoomView{}, err
	}
	return RoomView{RoomRecord: rec, Participants: ps}, nil
}

// policyRoom is what the policy functions read of a room.
func policyRoom(v RoomView) voice.Room {
	s := v.Revision.Settings
	return voice.Room{Ended: v.Head.State == voice.StateEnded, HostAccountID: v.Head.HostAccountID, Visibility: s.Visibility, Speakers: s.Speakers}
}

// viewer returns the policy viewer of an account.
func (s *Service) viewer(ctx context.Context, accountID string) (voice.Viewer, Member, error) {
	m, err := s.d.Members.Member(ctx, accountID)
	if err != nil {
		return voice.Viewer{}, Member{}, err
	}
	return voice.Viewer{AccountID: accountID, Local: m.Local, Active: m.Active}, m, nil
}

// facts gathers the relations of viewer with a room for the policy functions (ADR-0100 §4).
func (s *Service) facts(ctx context.Context, v RoomView, viewer voice.Viewer, m Member) (voice.Facts, error) {
	f := voice.Facts{Limited: m.Limited}
	host := v.Head.HostAccountID
	if viewer.AccountID == "" || viewer.AccountID == host {
		return f, nil
	}
	others := []string{host}
	for _, p := range v.Participants {
		if p.AccountID == viewer.AccountID {
			f.Participant = true
			f.Cohost = p.Cohost()
		}
		if p.Cohost() && p.AccountID != host {
			others = append(others, p.AccountID)
		}
	}
	for _, id := range others {
		if id == viewer.AccountID {
			continue
		}
		blocked, err := s.d.Relations.Blocked(ctx, viewer.AccountID, id)
		if err != nil {
			return voice.Facts{}, err
		}
		if blocked {
			f.Blocked = true
			return f, nil
		}
	}
	banned, err := s.d.Repository.Banned(ctx, nil, v.ID, viewer.AccountID)
	if err != nil {
		return voice.Facts{}, err
	}
	f.Banned = banned
	inv, err := s.d.Repository.FindInvitation(ctx, nil, v.ID, viewer.AccountID)
	switch {
	case err == nil:
		f.Invited = !inv.Revoked
	case !errors.Is(err, ErrNotFound):
		return voice.Facts{}, err
	}
	if f.FollowsHost, err = s.d.Relations.Follows(ctx, viewer.AccountID, host); err != nil {
		return voice.Facts{}, err
	}
	if f.FollowedByHost, err = s.d.Relations.Follows(ctx, host, viewer.AccountID); err != nil {
		return voice.Facts{}, err
	}
	if f.SpeakGranted, err = s.d.Repository.SpeakGranted(ctx, nil, v.ID, viewer.AccountID); err != nil {
		return voice.Facts{}, err
	}
	return f, nil
}

// CanSpeak reports whether accountID may become a speaker in a room now without asking
// (voice.CanSpeakFreely, ADR-0100 §4): always for its host, and for a participant by the facts
// of the rule, its explicit permission included; never for anyone else. It marks the room as
// the API presents it to accountID.
func (s *Service) CanSpeak(ctx context.Context, accountID string, v RoomView) (bool, error) {
	if err := s.enabled(); err != nil {
		return false, err
	}
	return s.canSpeak(ctx, accountID, v)
}

// canSpeak is CanSpeak, reading only the facts that voice.CanSpeakFreely decides by.
func (s *Service) canSpeak(ctx context.Context, accountID string, v RoomView) (bool, error) {
	room := policyRoom(v)
	if accountID == "" || room.Ended {
		return false, nil
	}
	if accountID == room.HostAccountID {
		return true, nil
	}
	i := slices.IndexFunc(v.Participants, func(p Participant) bool { return p.AccountID == accountID })
	if i < 0 {
		return false, nil
	}
	if v.Participants[i].Cohost() {
		return true, nil
	}
	viewer, m, err := s.viewer(ctx, accountID)
	if err != nil {
		return false, err
	}
	f := voice.Facts{Participant: true, Limited: m.Limited}
	if f.SpeakGranted, err = s.d.Repository.SpeakGranted(ctx, nil, v.ID, accountID); err != nil {
		return false, err
	}
	if !f.SpeakGranted && !f.Limited {
		host := room.HostAccountID
		switch room.Speakers {
		case voice.SpeakersFollowers, voice.SpeakersMutuals:
			if f.FollowsHost, err = s.d.Relations.Follows(ctx, accountID, host); err != nil {
				return false, err
			}
		}
		switch room.Speakers {
		case voice.SpeakersFollowing, voice.SpeakersMutuals:
			if f.FollowedByHost, err = s.d.Relations.Follows(ctx, host, accountID); err != nil {
				return false, err
			}
		}
	}
	return voice.CanSpeakFreely(room, viewer, f), nil
}

// memberBatch is a Members that reads what seeing a room takes of many accounts at once, as the
// composition root's does.
type memberBatch interface {
	// SightOf returns Member of each of ids, by account, without MayStart, which seeing a room
	// does not read.
	SightOf(ctx context.Context, ids []string) (map[string]Member, error)
}

// followerBatch is a Relations that tells which of many accounts follow one, as the composition
// root's does.
type followerBatch interface {
	// FollowersAmong returns which of ids follow accountID.
	FollowersAmong(ctx context.Context, accountID string, ids []string) (map[string]bool, error)
}

// factsAmong returns, by account, the viewer and the facts of each of ids with the room of v, as
// viewer and facts return those of one, with a number of queries that does not grow with ids
// when Members and Relations read many accounts at once.
func (s *Service) factsAmong(ctx context.Context, v RoomView, ids []string) (map[string]voice.Viewer, map[string]voice.Facts, error) {
	members := make(map[string]Member, len(ids))
	if b, ok := s.d.Members.(memberBatch); ok {
		var err error
		if members, err = b.SightOf(ctx, ids); err != nil {
			return nil, nil, err
		}
	} else {
		for _, id := range ids {
			m, err := s.d.Members.Member(ctx, id)
			if err != nil {
				return nil, nil, err
			}
			members[id] = m
		}
	}
	viewers := make(map[string]voice.Viewer, len(ids))
	facts := make(map[string]voice.Facts, len(ids))
	host := v.Head.HostAccountID
	var others []string // the viewers with facts to read: every one but the host
	for _, id := range ids {
		m := members[id]
		viewers[id] = voice.Viewer{AccountID: id, Local: m.Local, Active: m.Active}
		facts[id] = voice.Facts{Limited: m.Limited}
		if id != "" && id != host && !slices.Contains(others, id) {
			others = append(others, id)
		}
	}
	if len(others) == 0 {
		return viewers, facts, nil
	}
	// The host and the co-hosts, whom a block with a viewer hides the room from.
	keepers := []string{host}
	for _, p := range v.Participants {
		if p.Cohost() && p.AccountID != host {
			keepers = append(keepers, p.AccountID)
		}
	}
	blocked := map[string]bool{}
	for _, k := range keepers {
		among, err := s.d.Relations.BlockedAmong(ctx, k, others)
		if err != nil {
			return nil, nil, err
		}
		for id, b := range among {
			if b && id != k {
				blocked[id] = true
			}
		}
	}
	var unblocked []string
	for _, id := range others {
		if !blocked[id] {
			unblocked = append(unblocked, id)
		}
	}
	own, err := s.d.Repository.ViewerFacts(ctx, nil, v.ID, unblocked)
	if err != nil {
		return nil, nil, err
	}
	followsHost := make(map[string]bool, len(unblocked))
	if b, ok := s.d.Relations.(followerBatch); ok && len(unblocked) > 0 {
		if followsHost, err = b.FollowersAmong(ctx, host, unblocked); err != nil {
			return nil, nil, err
		}
	} else {
		for _, id := range unblocked {
			if followsHost[id], err = s.d.Relations.Follows(ctx, id, host); err != nil {
				return nil, nil, err
			}
		}
	}
	followedByHost := map[string]bool{}
	if len(unblocked) > 0 {
		if followedByHost, err = s.d.Relations.Following(ctx, host, unblocked); err != nil {
			return nil, nil, err
		}
	}
	for _, id := range others {
		f := facts[id]
		for _, p := range v.Participants {
			if p.AccountID == id {
				f.Participant, f.Cohost = true, p.Cohost()
			}
		}
		if blocked[id] {
			f.Blocked = true
		} else {
			o := own[id]
			f.Banned, f.Invited, f.SpeakGranted = o.Banned, o.Invited, o.SpeakGranted
			f.FollowsHost, f.FollowedByHost = followsHost[id], followedByHost[id]
		}
		facts[id] = f
	}
	return viewers, facts, nil
}

// visibleAmongRooms reports, by room, whether accountID sees each room of views, as visible
// reports one, reading the viewer's member facts once and its relations with the rooms together.
func (s *Service) visibleAmongRooms(ctx context.Context, accountID string, views []RoomView) (map[string]bool, error) {
	viewer, m, err := s.viewer(ctx, accountID)
	if err != nil {
		return nil, err
	}
	facts, err := s.factsInRooms(ctx, views, viewer, m)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(views))
	for _, v := range views {
		out[v.ID] = voice.CanSee(policyRoom(v), viewer, facts[v.ID])
	}
	return out, nil
}

// listedAmongRooms reports, by room, whether each room of views is in the list of accountID: one
// that it sees and whose host it does not mute, unless it is in the room or invited to it
// (ADR-0100 §18). A mute only shortens the list: it never decides who sees a room (voice.CanSee).
func (s *Service) listedAmongRooms(ctx context.Context, accountID string, views []RoomView) (map[string]bool, error) {
	viewer, m, err := s.viewer(ctx, accountID)
	if err != nil {
		return nil, err
	}
	facts, err := s.factsInRooms(ctx, views, viewer, m)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(views))
	// muteable are the rooms that a mute of their host takes off the list, by host.
	muteable := map[string][]string{}
	var hosts []string
	for _, v := range views {
		f, host := facts[v.ID], v.Head.HostAccountID
		out[v.ID] = voice.CanSee(policyRoom(v), viewer, f)
		if !out[v.ID] || host == accountID || f.Participant || f.Invited {
			continue
		}
		if muteable[host] == nil {
			hosts = append(hosts, host)
		}
		muteable[host] = append(muteable[host], v.ID)
	}
	if len(hosts) == 0 {
		return out, nil
	}
	muted, err := s.d.Relations.MutedAmong(ctx, accountID, hosts)
	if err != nil {
		return nil, err
	}
	for _, host := range hosts {
		if !muted[host] {
			continue
		}
		for _, id := range muteable[host] {
			out[id] = false
		}
	}
	return out, nil
}

// factsInRooms returns, by room, the facts of viewer with each room of views, as facts returns
// those of one, with a number of queries that does not grow with views.
func (s *Service) factsInRooms(ctx context.Context, views []RoomView, viewer voice.Viewer, m Member) (map[string]voice.Facts, error) {
	out := make(map[string]voice.Facts, len(views))
	me := viewer.AccountID
	// The rooms whose facts depend on the viewer: those it does not host.
	var rooms []RoomView
	var keepers, hosts, roomIDs []string
	for _, v := range views {
		out[v.ID] = voice.Facts{Limited: m.Limited}
		if me == "" || me == v.Head.HostAccountID {
			continue
		}
		rooms, roomIDs = append(rooms, v), append(roomIDs, v.ID)
		if !slices.Contains(hosts, v.Head.HostAccountID) {
			hosts = append(hosts, v.Head.HostAccountID)
		}
		for _, k := range keepersOf(v) {
			if k != me && !slices.Contains(keepers, k) {
				keepers = append(keepers, k)
			}
		}
	}
	if len(rooms) == 0 {
		return out, nil
	}
	blocked, err := s.d.Relations.BlockedAmong(ctx, me, keepers)
	if err != nil {
		return nil, err
	}
	own, err := s.d.Repository.ViewerFactsInRooms(ctx, nil, me, roomIDs)
	if err != nil {
		return nil, err
	}
	followsHost, err := s.d.Relations.Following(ctx, me, hosts)
	if err != nil {
		return nil, err
	}
	followedBy := make(map[string]bool, len(hosts))
	if b, ok := s.d.Relations.(followerBatch); ok {
		if followedBy, err = b.FollowersAmong(ctx, me, hosts); err != nil {
			return nil, err
		}
	} else {
		for _, h := range hosts {
			if followedBy[h], err = s.d.Relations.Follows(ctx, h, me); err != nil {
				return nil, err
			}
		}
	}
	for _, v := range rooms {
		f := out[v.ID]
		for _, p := range v.Participants {
			if p.AccountID == me {
				f.Participant, f.Cohost = true, p.Cohost()
			}
		}
		if slices.ContainsFunc(keepersOf(v), func(k string) bool { return k != me && blocked[k] }) {
			f.Blocked = true
		} else {
			o := own[v.ID]
			f.Banned, f.Invited, f.SpeakGranted = o.Banned, o.Invited, o.SpeakGranted
			f.FollowsHost, f.FollowedByHost = followsHost[v.Head.HostAccountID], followedBy[v.Head.HostAccountID]
		}
		out[v.ID] = f
	}
	return out, nil
}

// keepersOf returns the host and the co-hosts of a room, whom a block with a viewer hides the
// room from.
func keepersOf(v RoomView) []string {
	out := []string{v.Head.HostAccountID}
	for _, p := range v.Participants {
		if p.Cohost() && p.AccountID != v.Head.HostAccountID {
			out = append(out, p.AccountID)
		}
	}
	return out
}

// visible reports whether an account sees a room.
func (s *Service) visible(ctx context.Context, v RoomView, accountID string) (bool, error) {
	viewer, m, err := s.viewer(ctx, accountID)
	if err != nil {
		return false, err
	}
	f, err := s.facts(ctx, v, viewer, m)
	if err != nil {
		return false, err
	}
	return voice.CanSee(policyRoom(v), viewer, f), nil
}

// canHost reports whether an account may host a room now (ADR-0100 §2).
func (s *Service) canHost(ctx context.Context, accountID string) (bool, error) {
	m, err := s.d.Members.Member(ctx, accountID)
	if err != nil {
		return false, err
	}
	everyone, err := s.d.Members.EveryoneStarts(ctx)
	if err != nil {
		return false, err
	}
	return voice.CanHost(voice.HostFacts{Local: m.Local, Active: m.Active, Limited: m.Limited, EveryoneStarts: everyone, MayStart: m.MayStart}), nil
}

// grant asks the transport for the grant of a session, outside any transaction.
func (s *Service) grant(ctx context.Context, room RoomRef, session Session, canSpeak bool) (Grant, error) {
	g, err := s.d.Transport.Grant(ctx, room, session, canSpeak)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "the voice transport gave no grant", slog.String("room", room.ID), slog.Any("error", err))
		return Grant{}, errors.Join(ErrTransportUnavailable, err)
	}
	if s.d.Transport.Capabilities().ServerEnforced {
		s.markPending(ctx, session.ID)
	}
	return g, nil
}
