// SPDX-License-Identifier: AGPL-3.0-only

package account

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
)

// Deps are the ports and settings a Service uses.
type Deps struct {
	UnitOfWork uow.UnitOfWork
	Repository Repository
	Clock      kernel.Clock
	IDs        kernel.IDGenerator
	// Sealer encrypts actor private keys for storage.
	Sealer *kernel.Sealer
	// Host is the serving domain that every local actor URI uses (ADR-0018).
	Host string
	// GenerateKey generates actor keys; nil means GenerateKey.
	GenerateKey KeyGenerator
	// RenderProfileText renders the typed note and field values of a local profile to HTML,
	// as the text of a post is rendered (the content module), with rel="me" on the links of a
	// field; nil escapes the text.
	RenderProfileText func(ctx context.Context, text string, field bool) (string, error)
	// CheckProfileImage fails with an error wrapping ErrUnusableImage unless a media file is
	// an image that the account uploaded and that was processed successfully (the content
	// module), which then makes its variants for prop (account.PropertyAvatar or
	// account.PropertyHeader); nil accepts no image.
	CheckProfileImage func(ctx context.Context, accountID, mediaID string, prop account.ProfileProperty) error
	// Sanitizer cleans the HTML of remote profiles (ADR-0019 §2); remote actors cannot be
	// stored without it.
	Sanitizer kernel.HTMLSanitizer
	// RecordRemoteImage records the avatar or header image of a remote actor at url inside tx
	// and returns its media file ID (the content module); nil keeps remote profiles without
	// images.
	RecordRemoteImage func(ctx context.Context, tx uow.Tx, accountID, url string, prop account.ProfileProperty) (string, error)
	// RecordRemoteEmojis records the custom emoji of a remote profile inside tx, as the emoji of
	// domain with their images owned by the account, and returns their IDs, sorted (the content
	// module, ADR-0051 §3); nil keeps remote profiles without custom emoji.
	RecordRemoteEmojis func(ctx context.Context, tx uow.Tx, accountID, domain string, emojis []RemoteEmojiInput) ([]string, error)
	// LocalEmojis returns the IDs, sorted, of the enabled local custom emoji that the texts of
	// a local profile use as :shortcode: (the content module, ADR-0051 §3); nil records none.
	LocalEmojis func(ctx context.Context, texts ...string) ([]string, error)
	// CanonicalHost returns the canonical form of a host, A-labels in lower case, and an error for
	// what is none (the federation module); nil refuses every attribution domain.
	CanonicalHost func(host string) (string, error)
	// ProfileReview asks the decision hook local.profile about the updates of local profiles
	// (ADR-0147); its zero value asks nothing.
	ProfileReview ProfileReview
}

// ErrUnusableImage reports an avatar or header that is not a processed image of the account.
var ErrUnusableImage = errors.New("account: the media file is not a processed image of the account")

// Service runs the account module's use cases.
type Service struct {
	d Deps
	// deletionHold is set once, while the server is assembled (SetDeletionHold).
	deletionHold DeletionHold
}

// NewService returns a Service on d.
func NewService(d Deps) *Service {
	if d.GenerateKey == nil {
		d.GenerateKey = GenerateKey
	}
	return &Service{d: d}
}

// LocalAccountInput describes a new local account.
type LocalAccountInput struct {
	// UserID is the identity module's user that logs in as the account.
	UserID   string
	Username string
	// DisplayName is the display name of the first profile revision; it may be empty.
	DisplayName string
	// Indexable is the indexable of the first profile revision: the instance setting
	// indexable_default (FR-412, ADR-0057).
	Indexable bool
}

// PreparedLocalAccount is a local account with its IDs, time, and sealed keys fixed, ready to
// be written by WriteLocalAccount. Preparing does the slow and external work (key generation,
// sealing through the KeyManager) outside the transaction, so that a retried transaction
// writes the same values.
type PreparedLocalAccount struct {
	Account account.Account
	Local   account.LocalAccount
	Profile account.ProfileRevision
	keys    []preparedKey
}

type preparedKey struct {
	key    account.Key
	sealed []byte
}

// PrepareLocalAccount validates in and generates everything a new local account needs.
// It writes nothing. The first profile revision is discoverable: a new account appears in the
// account search and the suggestions until its owner turns that off (FR-307).
func (s *Service) PrepareLocalAccount(ctx context.Context, in LocalAccountInput) (*PreparedLocalAccount, error) {
	if in.UserID == "" {
		return nil, errors.New("account: a local account needs a user")
	}
	if err := account.ValidateUsername(in.Username); err != nil {
		return nil, err
	}
	now := s.d.Clock.Now()
	a := account.Account{ID: s.d.IDs.NewID(), Domain: account.LocalDomain, ActorType: account.ActorPerson, CreatedAt: now}
	a.URI = account.ActorURI(s.d.Host, a.ID)
	keys, err := s.prepareKeys(ctx, a, now)
	if err != nil {
		return nil, err
	}
	return &PreparedLocalAccount{
		Account: a,
		Local: account.LocalAccount{
			AccountID:          a.ID,
			UserID:             in.UserID,
			Username:           in.Username,
			UsernameNormalized: account.NormalizeUsername(in.Username),
		},
		Profile: account.ProfileRevision{
			ID:           s.d.IDs.NewID(),
			AccountID:    a.ID,
			Seq:          1,
			DisplayName:  in.DisplayName,
			Discoverable: true,
			Indexable:    in.Indexable,
			RevisedAt:    now,
			Source:       &account.ProfileSource{},
		},
		keys: keys,
	}, nil
}

func (s *Service) prepareKeys(ctx context.Context, a account.Account, now time.Time) ([]preparedKey, error) {
	out := make([]preparedKey, 0, len(LocalKeyAlgorithms))
	for _, alg := range LocalKeyAlgorithms {
		priv, err := s.d.GenerateKey(alg)
		if err != nil {
			return nil, fmt.Errorf("account: generate %s key: %w", alg, err)
		}
		if err := checkAlgorithm(alg, priv); err != nil {
			return nil, err
		}
		pubPEM, fingerprint, err := encodePublicKey(priv.Public())
		if err != nil {
			return nil, fmt.Errorf("account: encode %s public key: %w", alg, err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(priv)
		if err != nil {
			return nil, fmt.Errorf("account: encode %s private key: %w", alg, err)
		}
		k := account.Key{
			ID:           s.d.IDs.NewID(),
			AccountID:    a.ID,
			KeyID:        account.KeyIRI(a.URI, alg),
			Algorithm:    alg,
			PublicKeyPEM: pubPEM,
			Fingerprint:  fingerprint,
			CreatedAt:    now,
		}
		sealed, err := s.d.Sealer.Seal(ctx, der, PrivateKeyAAD(k.ID))
		if err != nil {
			return nil, fmt.Errorf("account: seal %s private key: %w", alg, err)
		}
		out = append(out, preparedKey{key: k, sealed: sealed})
	}
	return out, nil
}

// WriteLocalAccount writes a prepared local account inside tx and emits its events, so that
// another module's command (such as user registration) can create the account in its own
// transaction. It fails with ErrUsernameTaken when the username is taken.
func (s *Service) WriteLocalAccount(ctx context.Context, tx uow.Tx, p *PreparedLocalAccount) error {
	repo := s.d.Repository
	if err := repo.InsertAccount(ctx, tx, p.Account); err != nil {
		return err
	}
	if err := repo.InsertLocalAccount(ctx, tx, p.Local); err != nil {
		return err
	}
	if err := writeKeys(ctx, tx, repo, p.keys); err != nil {
		return err
	}
	if err := repo.InsertProfileRevision(ctx, tx, p.Profile); err != nil {
		return err
	}
	if err := tx.Emit(ctx, LocalAccountCreated{Account: p.Account, Local: p.Local}); err != nil {
		return err
	}
	return tx.Emit(ctx, ProfileRevised{Revision: p.Profile})
}

func writeKeys(ctx context.Context, tx uow.Tx, repo Repository, keys []preparedKey) error {
	for _, k := range keys {
		if err := repo.InsertKey(ctx, tx, k.key, k.sealed); err != nil {
			return err
		}
	}
	return nil
}

// CreateLocalAccount creates a local account for an existing user, with RSA and Ed25519 keys
// and an initial profile revision.
func (s *Service) CreateLocalAccount(ctx context.Context, in LocalAccountInput) (account.Account, error) {
	p, err := s.PrepareLocalAccount(ctx, in)
	if err != nil {
		return account.Account{}, err
	}
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return s.WriteLocalAccount(ctx, tx, p) })
	if err != nil {
		return account.Account{}, err
	}
	return p.Account, nil
}

// EnsureInstanceActor returns the instance actor (the local Application actor that signs the
// instance's own requests), creating it with its keys on first use. Concurrent calls agree on
// one actor.
func (s *Service) EnsureInstanceActor(ctx context.Context) (account.Account, error) {
	a, err := s.d.Repository.FindInstanceActor(ctx)
	if !errors.Is(err, ErrNotFound) {
		return a, err
	}
	now := s.d.Clock.Now()
	a = account.Account{ID: s.d.IDs.NewID(), Domain: account.LocalDomain, ActorType: account.ActorApplication, CreatedAt: now}
	a.URI = account.ActorURI(s.d.Host, a.ID)
	keys, err := s.prepareKeys(ctx, a, now)
	if err != nil {
		return account.Account{}, err
	}
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.d.Repository.InsertAccount(ctx, tx, a); err != nil {
			return err
		}
		return writeKeys(ctx, tx, s.d.Repository, keys)
	})
	if errors.Is(err, ErrInstanceActorExists) {
		return s.d.Repository.FindInstanceActor(ctx)
	}
	if err != nil {
		return account.Account{}, err
	}
	return a, nil
}

// ProfileInput is the content of a new profile revision.
type ProfileInput struct {
	DisplayName  string
	NoteHTML     string
	Locked       bool
	Bot          bool
	Discoverable bool
	Indexable    bool
	AIOptOut     bool
	// Feed is the owner's choice about the Atom feed; the zero value follows Indexable.
	Feed account.FeedSetting
	// FollowsVisibility is who may read the follows and followers lists; the zero value is public.
	FollowsVisibility account.FollowsVisibility
	AvatarMediaID     string
	HeaderMediaID     string
	// Fields are numbered by their order.
	Fields []account.ProfileField
	// Source is what the owner typed, nil for none; its FieldValues match Fields.
	Source *account.ProfileSource
	// EmojiIDs are the custom emoji of the display name, note, and fields, sorted.
	EmojiIDs []string
	// AttributionDomains are the websites whose pages may credit the account, normalized
	// (account.NormalizeAttributionDomains).
	AttributionDomains []string
}

// IsMediaReferenced reports whether any profile revision, current or not, uses a media file as
// its avatar or header. It implements content.MediaReferrer, so that the cleanup of unattached
// uploads keeps profile images.
func (s *Service) IsMediaReferenced(ctx context.Context, mediaID string) (bool, error) {
	return s.d.Repository.IsMediaReferenced(ctx, mediaID)
}

// IsEmojiReferenced reports whether any profile revision, current or not, uses a custom emoji in
// its display name, note, or fields. It implements content.EmojiReferrer, so that the purge of
// remote custom emoji keeps those of profiles.
func (s *Service) IsEmojiReferenced(ctx context.Context, emojiID string) (bool, error) {
	return s.d.Repository.IsEmojiReferenced(ctx, emojiID)
}

// ReviseProfile records a new revision of an account's profile and makes it current.
func (s *Service) ReviseProfile(ctx context.Context, accountID string, in ProfileInput) (account.ProfileRevision, error) {
	return s.reviseProfile(ctx, accountID, in, reviseOptions{})
}

// errProfileChanged reports that the current profile revision is no longer the one that a
// revision was built on.
var errProfileChanged = errors.New("account: the profile changed concurrently")

// reviseOptions are the options of reviseProfile.
type reviseOptions struct {
	// baseSeq, when not nil, fails the revision with errProfileChanged unless the current revision
	// has that seq (0 for none).
	baseSeq *int
	// id is the ID of the new revision, fixed before the transaction; "" generates one.
	id string
	// inTx runs inside the transaction after the revision is stored; nil runs nothing.
	inTx func(ctx context.Context, tx uow.Tx) error
}

// reviseProfile records a new revision like ReviseProfile, with the options of o.
func (s *Service) reviseProfile(ctx context.Context, accountID string, in ProfileInput, o reviseOptions) (account.ProfileRevision, error) {
	id := o.id
	if id == "" {
		id = s.d.IDs.NewID()
	}
	base := account.ProfileRevision{
		ID:                id,
		AccountID:         accountID,
		DisplayName:       in.DisplayName,
		NoteHTML:          in.NoteHTML,
		Locked:            in.Locked,
		Bot:               in.Bot,
		Discoverable:      in.Discoverable,
		Indexable:         in.Indexable,
		AIOptOut:          in.AIOptOut,
		Feed:              in.Feed.Normalize(),
		FollowsVisibility: in.FollowsVisibility.Normalize(),
		AvatarMediaID:     in.AvatarMediaID,
		HeaderMediaID:     in.HeaderMediaID,
		RevisedAt:         s.d.Clock.Now(),
		Source:            in.Source,
		EmojiIDs:          in.EmojiIDs,

		AttributionDomains: in.AttributionDomains,
	}
	if in.Source != nil && len(in.Source.FieldValues) != len(in.Fields) {
		return account.ProfileRevision{}, fmt.Errorf("account: %d field sources for %d fields", len(in.Source.FieldValues), len(in.Fields))
	}
	for i, f := range in.Fields {
		f.Position = i
		base.Fields = append(base.Fields, f)
	}
	var rev account.ProfileRevision
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		rev = base
		head, err := s.d.Repository.ProfileHead(ctx, tx, accountID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if o.baseSeq != nil && head.Seq != *o.baseSeq {
			return errProfileChanged
		}
		rev.Seq = head.Seq + 1
		indexableChanged := false
		switch cur, err := s.d.Repository.CurrentProfile(ctx, tx, accountID); {
		case errors.Is(err, ErrNotFound):
		case err != nil:
			return err
		default:
			indexableChanged = cur.Indexable != rev.Indexable
		}
		if err := s.d.Repository.InsertProfileRevision(ctx, tx, rev); err != nil {
			return err
		}
		if o.inTx != nil {
			if err := o.inTx(ctx, tx); err != nil {
				return err
			}
		}
		return tx.Emit(ctx, ProfileRevised{Revision: rev, IndexableChanged: indexableChanged})
	})
	if err != nil {
		return account.ProfileRevision{}, err
	}
	return rev, nil
}

// LifecycleInput describes a lifecycle event to record.
type LifecycleInput struct {
	AccountID          string
	Kind               account.LifecycleKind
	InitiatedBy        account.Initiator
	ModerationActionID string
	// DeletionDueAt is required for account.LifecycleDeletionScheduled and forbidden otherwise.
	DeletionDueAt *time.Time
}

// RecordLifecycleEvent records a lifecycle event of an account and updates its lifecycle state.
func (s *Service) RecordLifecycleEvent(ctx context.Context, in LifecycleInput) (account.LifecycleEvent, error) {
	if (in.Kind == account.LifecycleDeletionScheduled) != (in.DeletionDueAt != nil) {
		return account.LifecycleEvent{}, errors.New("account: a deletion due time is required for, and only for, deletion_scheduled")
	}
	e := account.LifecycleEvent{
		ID:                 s.d.IDs.NewID(),
		AccountID:          in.AccountID,
		Kind:               in.Kind,
		InitiatedBy:        in.InitiatedBy,
		ModerationActionID: in.ModerationActionID,
		OccurredAt:         s.d.Clock.Now(),
	}
	if in.DeletionDueAt != nil {
		due := kernel.Normalize(*in.DeletionDueAt)
		e.DeletionDueAt = &due
	}
	err := s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.d.Repository.InsertLifecycleEvent(ctx, tx, e); err != nil {
			return err
		}
		return tx.Emit(ctx, LifecycleEventRecorded{Event: e})
	})
	if err != nil {
		return account.LifecycleEvent{}, err
	}
	return e, nil
}

// ActorURI returns the ActivityPub id of a local account on host (ADR-0018), the URI that every
// local account gets when it is created.
func ActorURI(host, accountID string) string { return account.ActorURI(host, accountID) }

// Actor is an account with what is needed to present it: its handle and current profile
// (when it has them), public keys, and lifecycle state.
type Actor struct {
	Account   account.Account
	Local     *account.LocalAccount // nil unless a local account (the instance actor has none)
	Handle    *account.Handle
	Profile   *account.ProfileRevision
	Keys      []account.Key
	Lifecycle account.LifecycleState
}

// Deleted reports whether a is deleted, locally or on its own server. Deletion is final.
func (a Actor) Deleted() bool { return a.Lifecycle.State == account.StateDeleted }

// IsInstanceActor reports whether a is the instance actor.
func (a Actor) IsInstanceActor() bool {
	return a.Account.IsLocal() && a.Account.ActorType == account.ActorApplication
}

// ActivityStreamsType returns the AS2 type a is published as: its actor type, except that a
// person whose profile is a bot's is a Service (Mastodon's bot flag).
func (a Actor) ActivityStreamsType() string {
	t := a.Account.ActorType
	if t == account.ActorPerson && a.Profile != nil && a.Profile.Bot {
		t = account.ActorService
	}
	return activityStreamsTypes[t]
}

// activityStreamsTypes maps actor types to AS2 types, the inverse of ActorTypeOf.
var activityStreamsTypes = map[account.ActorType]string{
	account.ActorPerson:       "Person",
	account.ActorService:      "Service",
	account.ActorApplication:  "Application",
	account.ActorGroup:        "Group",
	account.ActorOrganization: "Organization",
}

// PublishedKey returns the key that a's document publishes as publicKey: its RSA key at
// {actor}#main-key (ADR-0006), false when it has none.
func (a Actor) PublishedKey() (account.Key, bool) {
	for _, k := range a.Keys {
		if k.Algorithm == account.KeyRSASHA256 && k.KeyID == account.KeyIRI(a.Account.URI, account.KeyRSASHA256) {
			return k, true
		}
	}
	return account.Key{}, false
}

// AssertionKey returns the key that a's document publishes in assertionMethod: its Ed25519 key
// at {actor}#ed25519-key, which signs its integrity proofs (FEP-521a, FEP-8b32), false when it
// has none.
func (a Actor) AssertionKey() (account.Key, bool) {
	for _, k := range a.Keys {
		if k.Algorithm == account.KeyEd25519 && k.KeyID == account.KeyIRI(a.Account.URI, account.KeyEd25519) {
			return k, true
		}
	}
	return account.Key{}, false
}

// FindByID returns the actor with an account ID. It fails with ErrNotFound when there is none.
func (s *Service) FindByID(ctx context.Context, id string) (Actor, error) {
	parts, err := s.d.Repository.FindActorParts(ctx, []string{id})
	if err != nil {
		return Actor{}, err
	}
	return actorIn(parts, id)
}

// FindByIDs returns the accounts of ids that exist, by ID, as FindByID returns one: with one
// query whatever the number of ids (Repository.FindActorParts).
func (s *Service) FindByIDs(ctx context.Context, ids []string) (map[string]Actor, error) {
	out := make(map[string]Actor, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	parts, err := s.d.Repository.FindActorParts(ctx, ids)
	if err != nil {
		return nil, err
	}
	for id, a := range parts.Accounts {
		actor, err := actorOf(parts, a)
		if err != nil {
			return nil, err
		}
		out[id] = actor
	}
	return out, nil
}

// ExistingIDs returns, in ID order, the accounts among ids that exist, in one lookup.
func (s *Service) ExistingIDs(ctx context.Context, ids []string) ([]string, error) {
	return s.d.Repository.ExistingAccountIDs(ctx, ids)
}

// RemoteInbox is where a remote actor receives activities, from the newest snapshot of its
// document.
type RemoteInbox struct {
	InboxURL string
	// SharedInboxURL is "" when the actor declares no shared inbox.
	SharedInboxURL string
}

// RemoteInbox returns the inboxes of a remote actor, for delivery. It fails with ErrNotFound
// for a local account and for a remote one that has never been fetched.
func (s *Service) RemoteInbox(ctx context.Context, accountID string) (RemoteInbox, error) {
	h, err := s.d.Repository.FindRemoteHead(ctx, accountID)
	if err != nil {
		return RemoteInbox{}, err
	}
	return RemoteInbox{InboxURL: h.InboxURL, SharedInboxURL: h.SharedInboxURL}, nil
}

// RemoteInboxes returns the inboxes of the remote accounts of accountIDs, by account, as
// RemoteInbox returns one, with one query; a local account, or a remote one never fetched, is
// left out.
func (s *Service) RemoteInboxes(ctx context.Context, accountIDs []string) (map[string]RemoteInbox, error) {
	heads, err := s.d.Repository.FindRemoteHeads(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]RemoteInbox, len(heads))
	for id, h := range heads {
		out[id] = RemoteInbox{InboxURL: h.InboxURL, SharedInboxURL: h.SharedInboxURL}
	}
	return out, nil
}

// RemoteInboxTx is RemoteInbox inside tx.
func (s *Service) RemoteInboxTx(ctx context.Context, tx uow.Tx, accountID string) (RemoteInbox, error) {
	h, err := s.d.Repository.FindRemoteHeadTx(ctx, tx, accountID)
	if err != nil {
		return RemoteInbox{}, err
	}
	return RemoteInbox{InboxURL: h.InboxURL, SharedInboxURL: h.SharedInboxURL}, nil
}

// KnownSharedInboxes returns at most limit distinct shared inboxes that remote actors not
// deleted declare in their newest documents, in order, after the shared inbox after ("" for
// the first batch). A local account's deletion reaches every known server through them.
func (s *Service) KnownSharedInboxes(ctx context.Context, after string, limit int) ([]string, error) {
	return s.d.Repository.ListKnownSharedInboxes(ctx, after, limit)
}

// SharedInboxesAmong reports which of urls a remote actor declares as its shared inbox: an
// inbox that names no recipient.
func (s *Service) SharedInboxesAmong(ctx context.Context, urls []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(urls) == 0 {
		return out, nil
	}
	shared, err := s.d.Repository.ListSharedInboxesAmong(ctx, urls)
	if err != nil {
		return nil, err
	}
	for _, u := range shared {
		out[u] = true
	}
	return out, nil
}

// CountKnownSharedInboxes counts the shared inboxes of KnownSharedInboxes.
func (s *Service) CountKnownSharedInboxes(ctx context.Context) (int, error) {
	return s.d.Repository.CountKnownSharedInboxes(ctx)
}

// AccountURIs returns the ActivityPub ids of the accounts of ids that exist, by ID, with one query.
func (s *Service) AccountURIs(ctx context.Context, ids []string) (map[string]string, error) {
	accounts, err := s.d.Repository.FindAccounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(accounts))
	for id, a := range accounts {
		out[id] = a.URI
	}
	return out, nil
}

// Ref says who an account is: its ActivityPub id, whether it is on this server, and whether
// it is deleted.
type Ref struct {
	URI            string
	Local, Deleted bool
}

// AccountRefs returns the Ref of each account of ids that exists, by ID, with two queries.
func (s *Service) AccountRefs(ctx context.Context, ids []string) (map[string]Ref, error) {
	accounts, err := s.d.Repository.FindAccounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	states, err := s.d.Repository.FindLifecycleStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Ref, len(accounts))
	for id, a := range accounts {
		out[id] = Ref{URI: a.URI, Local: a.IsLocal(), Deleted: states[id].State == account.StateDeleted}
	}
	return out, nil
}

// AccountDomain returns the domain of an account (account.LocalDomain for a local one). It
// fails with ErrNotFound when there is none.
// AccountDomains returns the domains of the accounts of ids that exist, by ID, as AccountDomain
// returns one, with one query.
func (s *Service) AccountDomains(ctx context.Context, ids []string) (map[string]string, error) {
	accounts, err := s.d.Repository.FindAccounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(accounts))
	for id, a := range accounts {
		out[id] = a.Domain
	}
	return out, nil
}

func (s *Service) AccountDomain(ctx context.Context, id string) (string, error) {
	a, err := s.d.Repository.FindAccount(ctx, id)
	if err != nil {
		return "", err
	}
	return a.Domain, nil
}

// AccountDomainTx is AccountDomain inside tx.
func (s *Service) AccountDomainTx(ctx context.Context, tx uow.Tx, id string) (string, error) {
	a, err := s.d.Repository.FindAccountTx(ctx, tx, id)
	if err != nil {
		return "", err
	}
	return a.Domain, nil
}

// AccountDomainsTx is AccountDomainTx of each of ids that exists, by account, with one query.
func (s *Service) AccountDomainsTx(ctx context.Context, tx uow.Tx, ids []string) (map[string]string, error) {
	accounts, err := s.d.Repository.FindAccountsTx(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(accounts))
	for id, a := range accounts {
		out[id] = a.Domain
	}
	return out, nil
}

// FindByURI returns the actor with an ActivityPub id, local or remote. It fails with
// ErrNotFound when there is none.
func (s *Service) FindByURI(ctx context.Context, uri string) (Actor, error) {
	a, err := s.d.Repository.FindAccountByURI(ctx, uri)
	if err != nil {
		return Actor{}, err
	}
	return s.actor(ctx, a)
}

// FindByURIs returns the actors of uris that exist, by URI, as FindByURI returns one, with one
// query for the accounts and one for their actors whatever the number of uris.
func (s *Service) FindByURIs(ctx context.Context, uris []string) (map[string]Actor, error) {
	accounts, err := s.d.Repository.FindAccountsByURIs(ctx, uris)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(accounts))
	for _, a := range accounts {
		ids = append(ids, a.ID)
	}
	actors, err := s.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Actor, len(accounts))
	for uri, a := range accounts {
		if act, ok := actors[a.ID]; ok {
			out[uri] = act
		}
	}
	return out, nil
}

// AnyOnDomain reports whether one of the accounts ids is on domain, for judging what the
// servers of a domain may see (content.ViewerRemote).
func (s *Service) AnyOnDomain(ctx context.Context, domain string, ids []string) (bool, error) {
	return s.d.Repository.AnyAccountOnDomain(ctx, domain, ids)
}

// AccountsOnDomain returns inside tx, in ID order, the accounts among ids that are on domain or
// one of its subdomains, for the follows that a domain suspension cuts (FR-717).
func (s *Service) AccountsOnDomain(ctx context.Context, tx uow.Tx, domain string, ids []string) ([]string, error) {
	if domain == account.LocalDomain || len(ids) == 0 {
		return nil, nil
	}
	return s.d.Repository.AccountsOnDomain(ctx, tx, domain, ids)
}

// ProfileIndexable reports the indexable of an account's current profile, false for an account
// without one.
func (s *Service) ProfileIndexable(ctx context.Context, id string) (bool, error) {
	actor, err := s.FindByID(ctx, id)
	switch {
	case errors.Is(err, ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	return actor.Profile != nil && actor.Profile.Indexable, nil
}

// ProfilesIndexable reports ProfileIndexable of each of ids, by account, with one query.
func (s *Service) ProfilesIndexable(ctx context.Context, ids []string) (map[string]bool, error) {
	actors, err := s.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		a, ok := actors[id]
		out[id] = ok && a.Profile != nil && a.Profile.Indexable
	}
	return out, nil
}

// AccountIDsOnDomain returns up to limit IDs of the accounts on domain or one of its subdomains in
// order, after the ID after ("" for the first page).
func (s *Service) AccountIDsOnDomain(ctx context.Context, domain, after string, limit int) ([]string, error) {
	return s.d.Repository.ListAccountIDsOnDomain(ctx, domain, after, limit)
}

// LocalAccountIDs returns up to limit local account IDs in order, after the ID after ("" for the
// first page), the instance actor included.
func (s *Service) LocalAccountIDs(ctx context.Context, after string, limit int) ([]string, error) {
	return s.d.Repository.ListLocalAccountIDs(ctx, after, limit)
}

// AvatarMediaIDTx returns the media file of the current avatar of an account, with what tx has
// written; "" for none, as for an account without a profile.
func (s *Service) AvatarMediaIDTx(ctx context.Context, tx uow.Tx, id string) (string, error) {
	rev, err := s.d.Repository.FindCurrentProfileTx(ctx, tx, id)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	return rev.AvatarMediaID, err
}

// IsLocal reports, inside tx, whether an account exists and is local. Projectors of other
// modules call it in the transaction of the event they project.
func (s *Service) IsLocal(ctx context.Context, tx uow.Tx, id string) (bool, error) {
	a, err := s.d.Repository.Account(ctx, tx, id)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return a.IsLocal(), nil
}

// LocalAmong reports, inside tx, which of ids are local accounts, as IsLocal reports one, with
// one query.
func (s *Service) LocalAmong(ctx context.Context, tx uow.Tx, ids []string) (map[string]bool, error) {
	out := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	accounts, err := s.d.Repository.FindAccountsTx(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for id, a := range accounts {
		if a.IsLocal() {
			out[id] = true
		}
	}
	return out, nil
}

// ActiveAmong reports which of ids are active accounts of users: not the instance actor, and neither
// deactivated, deleted, nor otherwise ended (Lifecycle.Active). It reads no profile.
func (s *Service) ActiveAmong(ctx context.Context, ids []string) (map[string]bool, error) {
	out := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	accounts, err := s.d.Repository.FindAccounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	states, err := s.d.Repository.FindLifecycleStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	for id, a := range accounts {
		st, ok := states[id]
		out[id] = a.ActorType != account.ActorApplication && (!ok || st.Active())
	}
	return out, nil
}

// NotifiableAmong reports, inside tx, which of ids are local accounts that their owners did not
// deactivate, as IsLocal and DeactivatedTx report one, with one query each.
func (s *Service) NotifiableAmong(ctx context.Context, tx uow.Tx, ids []string) (map[string]bool, error) {
	accounts, err := s.d.Repository.FindAccountsTx(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	var local []string
	for _, id := range ids {
		if a, ok := accounts[id]; ok && a.IsLocal() && !slices.Contains(local, id) {
			local = append(local, id)
		}
	}
	states, err := s.d.Repository.FindLifecycleStatesTx(ctx, tx, local)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(local))
	for _, id := range local {
		st, ok := states[id]
		out[id] = !ok || !st.Deactivated()
	}
	return out, nil
}

// DomainOf returns, inside tx, the domain of a remote account: account.LocalDomain ("") for a
// local account or one that does not exist.
func (s *Service) DomainOf(ctx context.Context, tx uow.Tx, id string) (string, error) {
	a, err := s.d.Repository.Account(ctx, tx, id)
	if errors.Is(err, ErrNotFound) {
		return account.LocalDomain, nil
	}
	if err != nil {
		return "", err
	}
	return a.Domain, nil
}

// FindByHandle returns the actor with a handle. username compares case-insensitively; domain is
// account.LocalDomain for local accounts. It fails with ErrNotFound when there is none.
func (s *Service) FindByHandle(ctx context.Context, username, domain string) (Actor, error) {
	h, err := s.d.Repository.FindHandle(ctx, account.NormalizeUsername(username), account.NormalizeDomain(domain))
	if err != nil {
		return Actor{}, err
	}
	return s.FindByID(ctx, h.AccountID)
}

// HandleQuery is a handle as FindByHandle takes it: a username, and a domain (account.LocalDomain
// for a local account), compared as FindByHandle compares them.
type HandleQuery struct {
	Username, Domain string
}

// FindByHandles returns the actors of the handles of queries that exist, by query, as
// FindByHandle returns each, with one query for the handles and one for their actors.
func (s *Service) FindByHandles(ctx context.Context, queries []HandleQuery) (map[HandleQuery]Actor, error) {
	names := make([]HandleName, len(queries))
	for i, q := range queries {
		names[i] = HandleName{UsernameNormalized: account.NormalizeUsername(q.Username), Domain: account.NormalizeDomain(q.Domain)}
	}
	handles, err := s.d.Repository.FindHandles(ctx, names)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, h := range handles {
		ids = append(ids, h.AccountID)
	}
	actors, err := s.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[HandleQuery]Actor, len(queries))
	for i, q := range queries {
		if h, ok := handles[names[i]]; ok {
			if a, ok := actors[h.AccountID]; ok {
				out[q] = a
			}
		}
	}
	return out, nil
}

// InstanceActor returns the instance actor. It fails with ErrNotFound before EnsureInstanceActor.
func (s *Service) InstanceActor(ctx context.Context) (Actor, error) {
	a, err := s.d.Repository.FindInstanceActor(ctx)
	if err != nil {
		return Actor{}, err
	}
	return s.actor(ctx, a)
}

// InstanceActorTx is InstanceActor inside tx.
func (s *Service) InstanceActorTx(ctx context.Context, tx uow.Tx) (Actor, error) {
	a, err := s.d.Repository.FindInstanceActorTx(ctx, tx)
	if err != nil {
		return Actor{}, err
	}
	parts, err := s.d.Repository.FindActorPartsTx(ctx, tx, []string{a.ID})
	if err != nil {
		return Actor{}, err
	}
	return actorIn(parts, a.ID)
}

// actor returns the actor of a, with its parts read by one query (Repository.FindActorParts).
func (s *Service) actor(ctx context.Context, a account.Account) (Actor, error) {
	parts, err := s.d.Repository.FindActorParts(ctx, []string{a.ID})
	if err != nil {
		return Actor{}, err
	}
	return actorIn(parts, a.ID)
}

// actorIn returns the actor of the account id among parts; it fails with ErrNotFound when parts
// have no such account.
func actorIn(parts ActorParts, id string) (Actor, error) {
	a, ok := parts.Accounts[id]
	if !ok {
		return Actor{}, fmt.Errorf("account %s: %w", id, ErrNotFound)
	}
	return actorOf(parts, a)
}

// FindByIDTx returns an account with its parts as FindByID does, read in tx with what tx has
// written (the data of the webhook messages, ADR-0060).
func (s *Service) FindByIDTx(ctx context.Context, tx uow.Tx, id string) (Actor, error) {
	parts, err := s.d.Repository.FindActorPartsTx(ctx, tx, []string{id})
	if err != nil {
		return Actor{}, err
	}
	return actorIn(parts, id)
}

// LifecycleStatesTx returns, inside tx, the lifecycle states of those of ids that have one, by
// account, with one query: what DeletedTx and DeactivatedTx read of each.
func (s *Service) LifecycleStatesTx(ctx context.Context, tx uow.Tx, ids []string) (map[string]account.LifecycleState, error) {
	return s.d.Repository.FindLifecycleStatesTx(ctx, tx, ids)
}

// DeletedTx reports, inside tx, whether an account is deleted (account.StateDeleted); an account
// without lifecycle events is not.
func (s *Service) DeletedTx(ctx context.Context, tx uow.Tx, id string) (bool, error) {
	st, err := s.d.Repository.FindLifecycleStateTx(ctx, tx, id)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return st.State == account.StateDeleted, nil
}

// LocalAccountsTx returns, inside tx, every local account of a user, ordered by account ID; the
// instance actor has none.
func (s *Service) LocalAccountsTx(ctx context.Context, tx uow.Tx) ([]account.LocalAccount, error) {
	return s.d.Repository.ListLocalAccounts(ctx, tx)
}

// LocalAccountOfUserTx returns the local account of a user as LocalAccountOfUser does, read in tx.
func (s *Service) LocalAccountOfUserTx(ctx context.Context, tx uow.Tx, userID string) (account.LocalAccount, error) {
	return s.d.Repository.FindLocalAccountByUserTx(ctx, tx, userID)
}

// LocalAccountIDOfUserTx returns the ID of the local account of a user, read in tx; ErrNotFound
// without one.
func (s *Service) LocalAccountIDOfUserTx(ctx context.Context, tx uow.Tx, userID string) (string, error) {
	la, err := s.d.Repository.FindLocalAccountByUserTx(ctx, tx, userID)
	if err != nil {
		return "", err
	}
	return la.AccountID, nil
}

// RemoteProfileURLsTx returns the profile pages of remote accounts as RemoteProfileURLs does,
// read in tx.
func (s *Service) RemoteProfileURLsTx(ctx context.Context, tx uow.Tx, accountIDs []string) (map[string]string, error) {
	if len(accountIDs) == 0 {
		return map[string]string{}, nil
	}
	return s.d.Repository.ListRemoteProfileURLsTx(ctx, tx, accountIDs)
}

// actorOf returns the actor of a with its parts among parts. A part that parts do not have is
// absent, but for the local account of a local actor other than the instance actor, which fails
// with ErrNotFound.
func actorOf(parts ActorParts, a account.Account) (Actor, error) {
	out := Actor{Account: a, Lifecycle: account.InitialLifecycleState(a.ID)}
	if a.IsLocal() && a.ActorType != account.ActorApplication {
		la, ok := parts.Locals[a.ID]
		if !ok {
			return Actor{}, fmt.Errorf("local account of %s: %w", a.ID, ErrNotFound)
		}
		out.Local = &la
	}
	if h, ok := parts.Handles[a.ID]; ok {
		out.Handle = &h
	}
	if p, ok := parts.Profiles[a.ID]; ok {
		out.Profile = &p
	}
	if out.Keys = parts.Keys[a.ID]; out.Keys == nil {
		out.Keys = []account.Key{} // as the repository's ListKeys of an account without keys
	}
	if st, ok := parts.Lifecycle[a.ID]; ok {
		out.Lifecycle = st
	}
	return out, nil
}

// UserLifecycle returns the lifecycle state of the local account a user logs in as, for
// sign-in (an account without lifecycle events is active). It fails with ErrNotFound when the
// user has no local account.
func (s *Service) UserLifecycle(ctx context.Context, userID string) (account.LifecycleState, error) {
	return s.d.Repository.FindLifecycleStateOfUser(ctx, userID)
}

// UserLifecycles returns UserLifecycle of each of userIDs that has a local account, by user, with
// one query for the accounts and one for their states.
func (s *Service) UserLifecycles(ctx context.Context, userIDs []string) (map[string]account.LifecycleState, error) {
	locals, err := s.d.Repository.FindLocalAccountsByUsers(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(locals))
	for _, la := range locals {
		ids = append(ids, la.AccountID)
	}
	states, err := s.d.Repository.FindLifecycleStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]account.LifecycleState, len(locals))
	for user, la := range locals {
		st, ok := states[la.AccountID]
		if !ok {
			st = account.InitialLifecycleState(la.AccountID)
		}
		out[user] = st
	}
	return out, nil
}

// UserLifecycleTx is UserLifecycle read in tx, with a lock where the database takes one.
func (s *Service) UserLifecycleTx(ctx context.Context, tx uow.Tx, userID string) (account.LifecycleState, error) {
	la, err := s.d.Repository.FindLocalAccountByUserTx(ctx, tx, userID)
	if err != nil {
		return account.LifecycleState{}, err
	}
	st, err := s.d.Repository.LifecycleState(ctx, tx, la.AccountID)
	if errors.Is(err, ErrNotFound) {
		return account.InitialLifecycleState(la.AccountID), nil
	}
	return st, err
}

// CountLocalUsers returns the number of local accounts of users that are not deleted, for
// NodeInfo's usage statistics. The instance actor is not counted.
func (s *Service) CountLocalUsers(ctx context.Context) (int, error) {
	return s.d.Repository.CountLocalAccounts(ctx)
}

// CountLocalUsersTx is CountLocalUsers read in tx.
func (s *Service) CountLocalUsersTx(ctx context.Context, tx uow.Tx) (int, error) {
	return s.d.Repository.CountLocalAccountsTx(ctx, tx)
}

// PrivateKey opens the sealed private key of a local actor's key.
func (s *Service) PrivateKey(ctx context.Context, k account.Key) (crypto.Signer, error) {
	sealed, err := s.d.Repository.FindSealedPrivateKey(ctx, k.ID)
	if err != nil {
		return nil, err
	}
	return s.openPrivateKey(ctx, k, sealed)
}

// openPrivateKey opens the sealed private key of k.
func (s *Service) openPrivateKey(ctx context.Context, k account.Key, sealed []byte) (crypto.Signer, error) {
	der, err := s.d.Sealer.Open(ctx, sealed, PrivateKeyAAD(k.ID))
	if err != nil {
		return nil, fmt.Errorf("account: open private key %s: %w", k.KeyID, err)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("account: parse private key %s: %w", k.KeyID, err)
	}
	signer, ok := parsed.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("account: private key %s is a %T", k.KeyID, parsed)
	}
	if err := checkAlgorithm(k.Algorithm, signer); err != nil {
		return nil, err
	}
	return signer, nil
}

// SigningKey returns the key ID and the opened private key that a local actor signs outbound
// requests with: its newest RSA key ({actor}#main-key), which every implementation verifies
// (ADR-0006). It fails with ErrNotFound when the account does not exist or has no
// RSA key, as a remote account has none.
func (s *Service) SigningKey(ctx context.Context, accountID string) (keyID string, key crypto.Signer, err error) {
	keys, err := s.d.Repository.ListKeys(ctx, accountID)
	if err != nil {
		return "", nil, err
	}
	var newest *account.Key
	for i := range keys {
		k := &keys[i]
		if k.Algorithm == account.KeyRSASHA256 && (newest == nil || k.CreatedAt.After(newest.CreatedAt)) {
			newest = k
		}
	}
	if newest == nil {
		return "", nil, fmt.Errorf("account: signing key of %s: %w", accountID, ErrNotFound)
	}
	signer, err := s.PrivateKey(ctx, *newest)
	if err != nil {
		return "", nil, err
	}
	return newest.KeyID, signer, nil
}

// ProofKey returns the key ID and the opened private key that a local actor signs the integrity
// proofs of its activities with (FEP-8b32): its newest Ed25519 key ({actor}#ed25519-key). It
// fails with ErrNotFound when the account does not exist or has no Ed25519 key.
func (s *Service) ProofKey(ctx context.Context, accountID string) (keyID string, key ed25519.PrivateKey, err error) {
	keys, err := s.d.Repository.ListKeys(ctx, accountID)
	if err != nil {
		return "", nil, err
	}
	var newest *account.Key
	for i := range keys {
		k := &keys[i]
		if k.Algorithm == account.KeyEd25519 && (newest == nil || k.CreatedAt.After(newest.CreatedAt)) {
			newest = k
		}
	}
	if newest == nil {
		return "", nil, fmt.Errorf("account: proof key of %s: %w", accountID, ErrNotFound)
	}
	signer, err := s.PrivateKey(ctx, *newest)
	if err != nil {
		return "", nil, err
	}
	priv, ok := signer.(ed25519.PrivateKey)
	if !ok {
		return "", nil, fmt.Errorf("account: proof key %s is a %T", newest.KeyID, signer)
	}
	return newest.KeyID, priv, nil
}

// ActorKeys are the keys a local actor signs its deliveries with, read together: the newest RSA
// key, as SigningKey returns it, and the newest Ed25519 key, opened by Proof as ProofKey returns
// it, so that a delivery that does not need it does not open it.
type ActorKeys struct {
	SigningKeyID string
	Signer       crypto.Signer
	// Proof opens the proof key; it fails with ErrNotFound when the actor has none.
	Proof func(ctx context.Context) (keyID string, key ed25519.PrivateKey, err error)
}

// DeliveryKeys returns the keys of a local actor with one query, as SigningKey and ProofKey read
// them. It fails as SigningKey does when the actor has no signing key.
func (s *Service) DeliveryKeys(ctx context.Context, accountID string) (ActorKeys, error) {
	keys, err := s.d.Repository.ListKeysWithSealed(ctx, accountID)
	if err != nil {
		return ActorKeys{}, err
	}
	newest := func(alg account.KeyAlgorithm) *KeyWithSealed {
		var out *KeyWithSealed
		for i := range keys {
			k := &keys[i]
			if k.Key.Algorithm == alg && (out == nil || k.Key.CreatedAt.After(out.Key.CreatedAt)) {
				out = k
			}
		}
		return out
	}
	open := func(ctx context.Context, k *KeyWithSealed) (crypto.Signer, error) {
		if k.Sealed == nil {
			return nil, fmt.Errorf("account: private key of %s: %w", k.Key.ID, ErrNotFound)
		}
		return s.openPrivateKey(ctx, k.Key, k.Sealed)
	}
	rsa := newest(account.KeyRSASHA256)
	if rsa == nil {
		return ActorKeys{}, fmt.Errorf("account: signing key of %s: %w", accountID, ErrNotFound)
	}
	signer, err := open(ctx, rsa)
	if err != nil {
		return ActorKeys{}, err
	}
	ed := newest(account.KeyEd25519)
	return ActorKeys{SigningKeyID: rsa.Key.KeyID, Signer: signer, Proof: func(ctx context.Context) (string, ed25519.PrivateKey, error) {
		if ed == nil {
			return "", nil, fmt.Errorf("account: proof key of %s: %w", accountID, ErrNotFound)
		}
		signer, err := open(ctx, ed)
		if err != nil {
			return "", nil, err
		}
		priv, ok := signer.(ed25519.PrivateKey)
		if !ok {
			return "", nil, fmt.Errorf("account: proof key %s is a %T", ed.Key.KeyID, signer)
		}
		return ed.Key.KeyID, priv, nil
	}}, nil
}

// ValidateUsername checks a new local username (account.ValidateUsername), so that other
// modules can reject one before doing expensive work.
func ValidateUsername(username string) error { return account.ValidateUsername(username) }

// LocalAccountOfUser returns the local account a user logs in as. It fails with ErrNotFound
// when the user has none.
// LocalAccountsOfUsers returns the local accounts of the users of userIDs that have one, by user
// ID, as LocalAccountOfUser returns one, with one query.
func (s *Service) LocalAccountsOfUsers(ctx context.Context, userIDs []string) (map[string]account.LocalAccount, error) {
	return s.d.Repository.FindLocalAccountsByUsers(ctx, userIDs)
}

func (s *Service) LocalAccountOfUser(ctx context.Context, userID string) (account.LocalAccount, error) {
	return s.d.Repository.FindLocalAccountByUser(ctx, userID)
}
