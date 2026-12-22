// SPDX-License-Identifier: AGPL-3.0-only

// Package stream defines the ports of the real-time updates that the streaming endpoint serves
// (FR-207, ADR-0016): modules publish signals after their transactions commit, and each open
// stream subscribes to the signals of its account. It also holds Hub, the in-process broker
// that implements both ports for one process, and Relay, which implements them for every
// process on a Bus, the port of the cross-process brokers (ADR-0050).
//
// A signal names what changed, not what a viewer sees: the subscriber reads the change back
// through the use cases of the module that owns it, which apply the visibility policy for that
// viewer. Delivery is best effort: a signal published while no stream is open, or to a stream
// that does not keep up, is lost, and clients catch up by reading the timelines and
// notifications again when they reconnect.
package stream

import (
	"context"
	"errors"
)

// Kind is the kind of a signal.
type Kind string

const (
	// KindHomeEntry signals a new entry of the home timelines (a post or a boost). It goes to
	// every subscriber, which decides whether its own home timeline lists the entry.
	KindHomeEntry Kind = "home_entry"
	// KindNotifications signals that an account may have new notifications, or that the counts of
	// its notification requests may have changed.
	KindNotifications Kind = "notifications"
	// KindNotificationsRead signals that an account read notifications: its read marker moved, or
	// it read NotificationID on its own. It goes to the account subscriptions of AccountID.
	KindNotificationsRead Kind = "notifications_read"
	// KindConversation signals that a conversation of an account's direct messages changed (a
	// new direct post, or the account read it): it goes to the account subscriptions of
	// AccountID, which read ConversationID again.
	KindConversation Kind = "conversation"
	// KindBlock and KindMute signal that AccountID made, changed, or undid its block or its mute
	// of TargetAccountID, and KindDomainMute its mute of Domain. They go to the account
	// subscriptions of AccountID, which read what is in force now.
	KindBlock      Kind = "block"
	KindMute       Kind = "mute"
	KindDomainMute Kind = "domain_mute"
	// KindAnnouncement signals that a server-wide announcement was published, changed while
	// published, or withdrawn (FR-726). It goes to every subscriber, which reads whether its
	// viewer sees the announcement now.
	KindAnnouncement Kind = "announcement"
	// KindPublicEntry signals a new post that the public timelines may list (ADR-0013 §20): it
	// goes to the timeline subscriptions of the timelines it names (OnLocal, OnFederated), each
	// of which decides whether its viewer's timeline lists the post.
	KindPublicEntry Kind = "public_entry"
	// KindStatusDeleted signals that the author, a moderator, or a remote Delete deleted the
	// status EntryID of AuthorAccountID (ADR-0013 §19). It goes to every account and timeline
	// subscription, each of which decides from AuthorDomain and Visibility whether its viewer may
	// have seen the status: the status is no longer there to read back.
	KindStatusDeleted Kind = "status_deleted"
	// KindStatusEdited signals that the status EntryID of AuthorAccountID has the new revision
	// RevisionID: its local author edited it, or a remote Update did. Without AccountID it goes,
	// as KindStatusDeleted does, to every account and timeline subscription, each of which
	// decides from AuthorDomain and Visibility whether its viewer may see the status. With
	// AccountID, an account the status mentions that may see it for that reason alone (of a
	// private or direct status), it goes to the account subscriptions of AccountID.
	KindStatusEdited Kind = "status_edited"
	// KindStatusChanged signals that what the status EntryID of AuthorAccountID shows besides its
	// revision changed: its reactions, its favourite or boost counts, or its link card. It goes,
	// as KindStatusDeleted does, to every account and timeline subscription, each of which reads
	// the status back as its viewer may see it. A Hub coalesces the signals of one status to at
	// most one every HubOptions.ChangeInterval, and numbers each one it delivers (ChangeSeq).
	KindStatusChanged Kind = "status_changed"

	// The signals of a voice chat room (ADR-0101 §3) go to the room subscriptions of their
	// RoomID only. KindVoiceRoom signals that the room or its participants changed: each
	// subscriber reads the room again.
	KindVoiceRoom Kind = "voice_room"
	// KindVoiceSignal carries MessageID, a message for the session To of the room that waits
	// in the KeyValueStore of the voice module: the subscriber of that session reads it.
	KindVoiceSignal Kind = "voice_signal"
	// KindVoiceMic carries the microphone of ParticipantID turned on or off (On).
	KindVoiceMic Kind = "voice_mic"
	// KindVoiceReaction carries the Emoji that ParticipantID reacted with.
	KindVoiceReaction Kind = "voice_reaction"
	// KindVoiceMute carries the session SessionID muted by the account By.
	KindVoiceMute Kind = "voice_mute"

	// KindTLSCertificate signals that the TLS certificate of Host changed in the database
	// (ADR-0163 §6): a process renewed, replaced, or revoked it. It goes to no stream: a Relay
	// hands it to its watchers (Relay.Watch), which read the current certificate of the host
	// from the database again. CertificateID names the certificate the sender installed, but
	// the receivers do not install it: a late or repeated signal never brings an older one
	// back.
	KindTLSCertificate Kind = "tls_certificate"
)

// Timeline names a public timeline whose new posts a timeline subscription receives (ADR-0013).
type Timeline string

const (
	// TimelineLocal is the local timeline: the posts of the local accounts.
	TimelineLocal Timeline = "local"
	// TimelineFederated is the federated timeline: the public posts of local and remote accounts.
	TimelineFederated Timeline = "federated"
)

// Valid reports whether t names a public timeline.
func (t Timeline) Valid() bool { return t == TimelineLocal || t == TimelineFederated }

// MaxEmojiSize is the largest Emoji of a KindVoiceReaction signal, in bytes: a Unicode emoji or
// a :shortcode: (ADR-0101 §3).
const MaxEmojiSize = 64

// ofAccount reports whether k is a kind that goes to the account subscriptions of its AccountID
// only.
func (k Kind) ofAccount() bool {
	switch k {
	case KindNotifications, KindNotificationsRead, KindConversation, KindBlock, KindMute, KindDomainMute:
		return true
	}
	return false
}

// IsVoice reports whether k is a kind of the voice chat rooms, which goes to the subscriptions
// of its room only.
func (k Kind) IsVoice() bool {
	switch k {
	case KindVoiceRoom, KindVoiceSignal, KindVoiceMic, KindVoiceReaction, KindVoiceMute:
		return true
	}
	return false
}

// IsInternal reports whether k is a signal of the processes themselves rather than of the
// streams: a Hub delivers it to no subscription, and a Relay hands it to its watchers.
func (k Kind) IsInternal() bool { return k == KindTLSCertificate }

// MaxNotificationIDs is how many notifications one KindNotificationsRead signal names, so that it
// fits MaxPayloadSize.
const MaxNotificationIDs = 20

// Event is one signal.
type Event struct {
	Kind Kind
	// AccountID is the account whose notifications, direct messages, blocks, or mutes changed
	// (KindNotifications, KindNotificationsRead, KindConversation, KindBlock, KindMute,
	// KindDomainMute), and the mentioned account
	// that a KindStatusEdited signal is for ("" for every subscription).
	AccountID string
	// ConversationID is the conversation of KindConversation.
	ConversationID string
	// TargetAccountID is the blocked or muted account of KindBlock and KindMute, and Domain the
	// muted domain of KindDomainMute.
	TargetAccountID string
	Domain          string
	// NotificationIDs are the notifications read past the read marker of KindNotificationsRead,
	// joined by commas so that events compare, at most MaxNotificationIDs; "" when the marker moved.
	NotificationIDs string
	// EntryID is the ID of the new timeline entry (KindHomeEntry, KindPublicEntry): a status ID
	// for a post, a boost ID for a boost; and the deleted, edited, or changed status of
	// KindStatusDeleted, KindStatusEdited, and KindStatusChanged.
	EntryID string
	// RevisionID is the new revision of the status of KindStatusEdited.
	RevisionID string
	// AuthorAccountID is the account of a KindHomeEntry entry: the author of the post, or the
	// booster. "" for a signal of a process that did not send it, which every stream checks. It
	// is the author of the status of KindStatusDeleted, KindStatusEdited, and KindStatusChanged.
	AuthorAccountID string
	// AuthorDomain ("" for a local author) and Visibility are those of the status of
	// KindStatusDeleted, KindStatusEdited, and KindStatusChanged.
	AuthorDomain string
	Visibility   string
	// ChangeSeq numbers the KindStatusChanged signals that a Hub delivers, from 1, so that the
	// streams of a process tell one delivery from another; the publisher leaves it 0, and it is
	// not sent to other processes.
	ChangeSeq uint64
	// OnLocal and OnFederated name the public timelines that may list the post of a
	// KindPublicEntry signal; at least one is set.
	OnLocal     bool
	OnFederated bool
	// AnnouncementID is the ID of the announcement that changed (KindAnnouncement).
	AnnouncementID string

	// RoomID is the voice chat room of a voice signal.
	RoomID string
	// MessageID names the message of KindVoiceSignal, and To the session it is for.
	MessageID string
	To        string
	// ParticipantID is the account of the participant of KindVoiceMic and KindVoiceReaction.
	ParticipantID string
	// On is the microphone of KindVoiceMic.
	On bool
	// Emoji is the reaction of KindVoiceReaction, at most MaxEmojiSize bytes, and
	// CustomEmojiID the custom emoji of this instance that it names ("" for a Unicode emoji).
	Emoji         string
	CustomEmojiID string
	// SessionID is the muted session of KindVoiceMute, and By the account that muted it.
	SessionID string
	By        string

	// Host is the host of KindTLSCertificate, and CertificateID the certificate that its sender
	// installed.
	Host          string
	CertificateID string
}

// Publisher publishes signals. Publish never blocks on subscribers or brokers and never fails
// the caller, so commit hooks can call it (uow.CommitHook).
type Publisher interface {
	Publish(e Event)
}

// Errors of Subscriber.Subscribe.
var (
	// ErrTooManySubscriptions reports that the process has as many open subscriptions as it
	// allows. An account at its own limit is never refused: its oldest subscription ends.
	ErrTooManySubscriptions = errors.New("stream: too many open subscriptions")
	// ErrClosed reports a broker that is shutting down.
	ErrClosed = errors.New("stream: the broker is closed")
	// ErrUnavailable reports a broker that cannot receive the signals of other processes right
	// now: its listener failed to start or was not ready in time. A later attempt may succeed.
	ErrUnavailable = errors.New("stream: the broker is unavailable")
)

// Subscriber opens subscriptions.
type Subscriber interface {
	// Subscribe opens a subscription to the signals of accountID: its notifications and every
	// home timeline entry. Close it when done. It may wait until the broker is ready to receive
	// the signals of every process, for as long as ctx allows and at most a bound of the
	// broker's own; a broker that is not ready by then reports ErrUnavailable.
	Subscribe(ctx context.Context, accountID string) (Subscription, error)
}

// RoomSubscriber opens the subscriptions of the voice chat rooms (ADR-0101 §3).
type RoomSubscriber interface {
	// SubscribeRoom opens a subscription of the session session to the signals of the voice
	// chat room roomID: every signal of the room but the ones for another session
	// (KindVoiceSignal to another To, KindVoiceMute of another SessionID). A subscription without
	// a session, a media node's (ADR-0101 §13), takes the KindVoiceMute of every session. It counts toward the
	// subscriptions of the process, not of an account, and waits for the broker as Subscribe
	// does.
	SubscribeRoom(ctx context.Context, roomID, session string) (Subscription, error)
}

// TimelineSubscriber opens the subscriptions of the public timeline streams (ADR-0013).
type TimelineSubscriber interface {
	// SubscribeTimeline opens a subscription of accountID to the KindPublicEntry signals of the
	// timeline t. It counts toward the subscriptions of the account, as Subscribe does, and
	// waits for the broker as Subscribe does.
	SubscribeTimeline(ctx context.Context, accountID string, t Timeline) (Subscription, error)
}

// Subscription is one open subscription.
type Subscription interface {
	// Events delivers the signals in the order they were published in each process; signals
	// of different processes may interleave in any order, and a cross-process broker may
	// deliver one twice.
	Events() <-chan Event
	// Done is closed when the subscription ends: Close was called, the subscriber fell behind
	// (its buffer filled up), the broker may have missed signals (the listener of a Relay
	// broke), or the broker closed.
	Done() <-chan struct{}
	// Close ends the subscription and releases it. Calling it again does nothing.
	Close()
}
