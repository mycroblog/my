// SPDX-License-Identifier: AGPL-3.0-only

package account

import (
	"context"
	"errors"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
)

var (
	// ErrNotFound reports that no row matches a lookup.
	ErrNotFound = kernel.NotFound("account: not found")
	// ErrUsernameTaken reports a local username that another local account already has,
	// compared case-insensitively.
	ErrUsernameTaken = errors.New("account: username is taken")
	// ErrInstanceActorExists reports a second instance actor: there is only one local
	// Application actor.
	ErrInstanceActorExists = errors.New("account: the instance actor already exists")
	// ErrActorDeleted reports a remote actor's document whose actor is deleted: deletion is final,
	// and what the erasure removed does not come back.
	ErrActorDeleted = errors.New("account: the remote actor is deleted")
	// ErrNotRemote reports a remote actor's document whose id is a local account's.
	ErrNotRemote = errors.New("account: not a remote account")
)

// Repository is the persistence port of the account module. The database
// adapters implement it and pass identitytest.AccountRepositoryContract.
//
// Methods that take a uow.Tx run inside that transaction; the others read committed data outside
// any transaction. Lookups that find nothing return an error wrapping ErrNotFound.
type Repository interface {
	TxReads

	// Resources and events, written by commands.

	// InsertAccount inserts an account. A second local Application actor fails with
	// ErrInstanceActorExists.
	InsertAccount(ctx context.Context, tx uow.Tx, a account.Account) error
	// InsertLocalAccount inserts the local subtype of an account. A username whose normalized
	// form is taken fails with ErrUsernameTaken.
	InsertLocalAccount(ctx context.Context, tx uow.Tx, la account.LocalAccount) error
	// InsertProfileRevision inserts a profile revision and its fields.
	InsertProfileRevision(ctx context.Context, tx uow.Tx, r account.ProfileRevision) error
	// InsertKey inserts a public key and, when sealedPrivateKey is not nil, the sealed private
	// key of a local actor.
	InsertKey(ctx context.Context, tx uow.Tx, k account.Key, sealedPrivateKey []byte) error
	// InsertLifecycleEvent inserts a lifecycle event.
	InsertLifecycleEvent(ctx context.Context, tx uow.Tx, e account.LifecycleEvent) error

	// Projections, written only by this module's projectors and rebuild.

	UpsertHandle(ctx context.Context, tx uow.Tx, h account.Handle) error
	DeleteAllHandles(ctx context.Context, tx uow.Tx) error
	// ProfileHead returns the head of an account with the Seq of the revision it points at.
	ProfileHead(ctx context.Context, tx uow.Tx, accountID string) (account.ProfileHead, error)
	UpsertProfileHead(ctx context.Context, tx uow.Tx, h account.ProfileHead) error
	DeleteAllProfileHeads(ctx context.Context, tx uow.Tx) error
	// LifecycleState returns the lifecycle state of an account inside tx, locking its row where
	// the database can, so that two transactions that change the lifecycle (the deletion job and
	// a cancellation) do not both act on the state they read.
	LifecycleState(ctx context.Context, tx uow.Tx, accountID string) (account.LifecycleState, error)
	UpsertLifecycleState(ctx context.Context, tx uow.Tx, s account.LifecycleState) error
	// NewestRemoteDeletion returns who initiated the newest remote_deleted event of an account:
	// InitiatedByRemote for its signed Delete, InitiatedBySystem for a 410. It fails with
	// ErrNotFound for an account without such an event. A nil tx reads outside any transaction.
	NewestRemoteDeletion(ctx context.Context, tx uow.Tx, accountID string) (account.Initiator, error)
	DeleteAllLifecycleStates(ctx context.Context, tx uow.Tx) error
	// UpsertRemoteHead points a remote actor's head at its newest snapshot.
	UpsertRemoteHead(ctx context.Context, tx uow.Tx, h account.RemoteHead) error
	DeleteAllRemoteHeads(ctx context.Context, tx uow.Tx) error
	// ListRemoteHeads returns every remote actor's head, ordered by account ID, for keeping
	// their fetch state across a rebuild.
	ListRemoteHeads(ctx context.Context, tx uow.Tx) ([]account.RemoteHead, error)
	// ListLatestRemoteSnapshotHeads returns, for every remote actor with a snapshot, the head
	// that its newest snapshot makes, last fetched when the snapshot was and with no failures,
	// ordered by account ID.
	ListLatestRemoteSnapshotHeads(ctx context.Context, tx uow.Tx) ([]account.RemoteHead, error)

	// Projection sources, in a stable order, for rebuilding the projections.

	// ListLocalAccounts returns every local account, ordered by account ID.
	ListLocalAccounts(ctx context.Context, tx uow.Tx) ([]account.LocalAccount, error)
	// ListProfileRevisionSeqs returns every profile revision as a head candidate
	// (account ID, revision ID, Seq), ordered by account ID and Seq.
	ListProfileRevisionSeqs(ctx context.Context, tx uow.Tx) ([]account.ProfileHead, error)
	// ListLifecycleEvents returns every lifecycle event, ordered by account ID and event ID.
	ListLifecycleEvents(ctx context.Context, tx uow.Tx) ([]account.LifecycleEvent, error)

	// Projection contents, ordered by account ID, for verifying the projections.

	ListHandles(ctx context.Context) ([]account.Handle, error)
	ListProfileHeads(ctx context.Context) ([]account.ProfileHead, error)
	ListLifecycleStates(ctx context.Context) ([]account.LifecycleState, error)

	// Lookups.

	FindAccount(ctx context.Context, id string) (account.Account, error)
	// Account is FindAccount inside tx.
	Account(ctx context.Context, tx uow.Tx, id string) (account.Account, error)
	// FindAccountByURI returns the account with an ActivityPub id.
	FindAccountByURI(ctx context.Context, uri string) (account.Account, error)
	// FindAccountsByURIs returns the accounts of uris that exist, by URI, as FindAccountByURI
	// returns one, with one query.
	FindAccountsByURIs(ctx context.Context, uris []string) (map[string]account.Account, error)
	// AnyAccountOnDomain reports whether one of the accounts ids is on domain.
	AnyAccountOnDomain(ctx context.Context, domain string, ids []string) (bool, error)
	// ExistingAccountIDs returns, in ID order, the accounts among ids that exist.
	ExistingAccountIDs(ctx context.Context, ids []string) ([]string, error)
	// FindActorParts reads the parts of the actors of ids that FindAccount, FindLocalAccount,
	// FindHandleOf, FindCurrentProfile, ListKeys, and FindLifecycleState read of one, with one
	// query whatever the number of ids. An ID without an account, or without a part, has no entry
	// in that part's map.
	FindActorParts(ctx context.Context, ids []string) (ActorParts, error)
	// FindAccounts returns the accounts of ids that exist, by ID, as FindAccount returns one, with
	// one query.
	FindAccounts(ctx context.Context, ids []string) (map[string]account.Account, error)
	// FindHandles returns the handles of names that exist, by name, as FindHandle returns each,
	// with one query.
	FindHandles(ctx context.Context, names []HandleName) (map[HandleName]account.Handle, error)
	// FindLifecycleStates returns the lifecycle states of the accounts of ids that have one, by
	// account, as FindLifecycleState returns one, with one query.
	FindLifecycleStates(ctx context.Context, ids []string) (map[string]account.LifecycleState, error)
	// FindLocalAccountsByUsers returns the local accounts of the users of userIDs that have one, by
	// user ID, as FindLocalAccountByUser returns one, with one query.
	FindLocalAccountsByUsers(ctx context.Context, userIDs []string) (map[string]account.LocalAccount, error)
	// AccountsOnDomain returns inside tx, in ID order, the accounts among ids that are on domain
	// or one of its subdomains.
	AccountsOnDomain(ctx context.Context, tx uow.Tx, domain string, ids []string) ([]string, error)
	// ListAccountIDsOnDomain returns up to limit IDs of the accounts on domain or one of its
	// subdomains in order, after the ID after ("" for the first page).
	ListAccountIDsOnDomain(ctx context.Context, domain, after string, limit int) ([]string, error)
	// ListLocalAccountIDs returns up to limit local account IDs in order, after the ID after (""
	// for the first page).
	ListLocalAccountIDs(ctx context.Context, after string, limit int) ([]string, error)
	// FindInstanceActor returns the local Application actor.
	FindInstanceActor(ctx context.Context) (account.Account, error)
	FindLocalAccount(ctx context.Context, accountID string) (account.LocalAccount, error)
	// FindLocalAccountByUser returns the local account a user logs in as.
	FindLocalAccountByUser(ctx context.Context, userID string) (account.LocalAccount, error)
	// FindHandle resolves a normalized username and a domain (account.LocalDomain for local
	// accounts) through the account_handles projection.
	FindHandle(ctx context.Context, usernameNormalized, domain string) (account.Handle, error)
	FindHandleOf(ctx context.Context, accountID string) (account.Handle, error)
	// FindCurrentProfile returns the revision that the account's profile head points at, with its fields.
	FindCurrentProfile(ctx context.Context, accountID string) (account.ProfileRevision, error)
	// FindLifecycleState returns the projected state; ErrNotFound means the account is active.
	FindLifecycleState(ctx context.Context, accountID string) (account.LifecycleState, error)
	// FindLifecycleStateOfUser returns the lifecycle state of the local account a user logs in
	// as, with one query: account.InitialLifecycleState of the account when it has none. It
	// fails with ErrNotFound when the user has no local account.
	FindLifecycleStateOfUser(ctx context.Context, userID string) (account.LifecycleState, error)
	// ListDueDeletions returns up to limit lifecycle states in deletion_scheduled whose
	// deletion is due at or before now, earliest due first.
	ListDueDeletions(ctx context.Context, now time.Time, limit int) ([]account.LifecycleState, error)
	// ListDueDeactivations returns up to limit lifecycle states in deactivated that began at or
	// before cutoff, longest deactivated first.
	ListDueDeactivations(ctx context.Context, cutoff time.Time, limit int) ([]account.LifecycleState, error)
	// FindLatestReactivation returns when the account was last reactivated; ErrNotFound when
	// it never was.
	FindLatestReactivation(ctx context.Context, accountID string) (time.Time, error)
	// FindLatestReactivationTx is FindLatestReactivation inside tx.
	FindLatestReactivationTx(ctx context.Context, tx uow.Tx, accountID string) (time.Time, error)
	// FindRemoteHead returns the head of a remote actor; ErrNotFound means the account is local
	// or has never been fetched.
	FindRemoteHead(ctx context.Context, accountID string) (account.RemoteHead, error)
	// FindRemoteHeads returns the heads of the remote actors of accountIDs that have one, by
	// account, as FindRemoteHead returns one, with one query.
	FindRemoteHeads(ctx context.Context, accountIDs []string) (map[string]account.RemoteHead, error)
	// ListKeys returns an account's public keys, oldest first.
	ListKeys(ctx context.Context, accountID string) ([]account.Key, error)
	// ListKeysWithSealed returns the keys of an account as ListKeys does, each with its sealed
	// private key as FindSealedPrivateKey reads it (nil for a key without one), with one query.
	ListKeysWithSealed(ctx context.Context, accountID string) ([]KeyWithSealed, error)
	// FindSealedPrivateKey returns the sealed private key of a local actor's key.
	FindSealedPrivateKey(ctx context.Context, accountKeyID string) ([]byte, error)
	// IsMediaReferenced reports whether any profile revision uses a media file as its avatar
	// or header.
	IsMediaReferenced(ctx context.Context, mediaID string) (bool, error)
	// IsEmojiReferenced reports whether any profile revision, current or not, uses a custom
	// emoji.
	IsEmojiReferenced(ctx context.Context, emojiID string) (bool, error)
	// CountLocalAccounts counts the local accounts of users (not the instance actor) that are
	// not deleted.
	CountLocalAccounts(ctx context.Context) (int, error)

	RemoteRepository
	MoveRepository
	AliasRepository
	LinkVerificationRepository
	SearchRepository
	SearchTermRepository
}

// TxReads are the reads of Repository that run in a transaction tx, with what tx has written, for the
// use cases that present what an event's transaction wrote (the data of the webhook messages,
// ADR-0060). Each one reads as the method of the same name without Tx does.
type TxReads interface {
	FindAccountTx(ctx context.Context, tx uow.Tx, id string) (account.Account, error)
	// FindActorPartsTx is FindActorParts inside tx.
	FindActorPartsTx(ctx context.Context, tx uow.Tx, ids []string) (ActorParts, error)
	FindInstanceActorTx(ctx context.Context, tx uow.Tx) (account.Account, error)
	FindRemoteHeadTx(ctx context.Context, tx uow.Tx, accountID string) (account.RemoteHead, error)
	FindLocalAccountTx(ctx context.Context, tx uow.Tx, accountID string) (account.LocalAccount, error)
	FindLocalAccountByUserTx(ctx context.Context, tx uow.Tx, userID string) (account.LocalAccount, error)
	FindHandleOfTx(ctx context.Context, tx uow.Tx, accountID string) (account.Handle, error)
	FindCurrentProfileTx(ctx context.Context, tx uow.Tx, accountID string) (account.ProfileRevision, error)
	FindLifecycleStateTx(ctx context.Context, tx uow.Tx, accountID string) (account.LifecycleState, error)
	// FindAccountsTx and FindLifecycleStatesTx are FindAccounts and FindLifecycleStates inside tx.
	FindAccountsTx(ctx context.Context, tx uow.Tx, ids []string) (map[string]account.Account, error)
	FindLifecycleStatesTx(ctx context.Context, tx uow.Tx, ids []string) (map[string]account.LifecycleState, error)
	ListKeysTx(ctx context.Context, tx uow.Tx, accountID string) ([]account.Key, error)
	ListRemoteProfileURLsTx(ctx context.Context, tx uow.Tx, accountIDs []string) (map[string]string, error)
	CountLocalAccountsTx(ctx context.Context, tx uow.Tx) (int, error)
}

// ActorParts are the parts of many actors, by account ID (Repository.FindActorParts).
type ActorParts struct {
	Accounts  map[string]account.Account
	Locals    map[string]account.LocalAccount
	Handles   map[string]account.Handle
	Profiles  map[string]account.ProfileRevision
	Keys      map[string][]account.Key
	Lifecycle map[string]account.LifecycleState
}

// KeyWithSealed is a key with its sealed private key, nil for a key without one.
type KeyWithSealed struct {
	Key    account.Key
	Sealed []byte
}

// HandleName names a handle by its normalized username and its domain (account.LocalDomain for a
// local account), as FindHandle takes it.
type HandleName struct {
	UsernameNormalized string
	Domain             string
}
