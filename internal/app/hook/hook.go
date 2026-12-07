// SPDX-License-Identifier: AGPL-3.0-only

// Package hook holds the use cases of the decision hooks (ADR-0147): asking a plugin about one
// subject before it is accepted, recording the answer, and the list, the cancellation, and the
// retention of the records.
//
// A module that owns a subject sees only Gate. It calls Decide before its transaction, carries the
// Result in, acts on Result.Effect with its own code, and calls LinkStatus and Applied in that
// transaction. A verdict never does anything here: this module owns no post, follow, or account.
//
// A record names its subject by a key and never holds the subject's content. For signup.check the
// key and the account are the ID that the registration makes for the account before its
// transaction, with neither the email nor the IP address; when the registration is rejected or
// fails later, no account row ever has that ID, and the record goes with the retention.
//
// The adapters of Plugin live in internal/adapter/hook and pass hooktest.HookPluginContract; those
// of Repository in internal/adapter/db/* and pass hooktest.HookRepositoryContract.
package hook

import (
	"context"
	"errors"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/hook"
)

// The types of the domain that other modules read, which may not import it.
type (
	// Name is hook.Name.
	Name = hook.Name
	// Outcome is hook.Outcome.
	Outcome = hook.Outcome
	// Record is hook.Record.
	Record = hook.Record
)

// The hooks.
const (
	InboundStatus = hook.InboundStatus
	InboundFollow = hook.InboundFollow
	SignupCheck   = hook.SignupCheck
	MediaCheck    = hook.MediaCheck
	LocalStatus   = hook.LocalStatus
	InboundActor  = hook.InboundActor
	LocalProfile  = hook.LocalProfile
)

// The effects a module acts on.
const (
	Allow           = hook.Allow
	Drop            = hook.Drop
	Flag            = hook.Flag
	MarkSensitive   = hook.MarkSensitive
	RequireApproval = hook.RequireApproval
	Reject          = hook.Reject
)

// The outcomes of the review of an appeal.
const (
	AppealUpheld     = hook.AppealUpheld
	AppealOverturned = hook.AppealOverturned
)

// EditSubjectKey is hook.EditSubjectKey: the subject key of local.status for an edit of a post.
func EditSubjectKey(statusID, revisionID string) string {
	return hook.EditSubjectKey(statusID, revisionID)
}

// Request is what a hook asks a plugin. Subject is the hook's own description of the subject, nil
// for the contract's probes; the adapter of Plugin knows each hook's type and sends what it holds.
type Request struct {
	Hook       hook.Name
	SubjectKey string
	Subject    any
}

// FollowSubject is the Subject of InboundFollow: the two parties of a follow from another server.
type FollowSubject struct {
	FollowerURI string
	FolloweeURI string
}

// LocalStatusSubject is the Subject of LocalStatus: a post of a local account before it is created.
// It holds the post as its author wrote it and how old the account is; the decision holds none of it.
type LocalStatusSubject struct {
	// StatusURI is the ActivityPub id the post would get.
	StatusURI string
	AuthorURI string
	// AuthorUsername is the author's local username.
	AuthorUsername   string
	AccountCreatedAt time.Time
	// Visibility is public, local, or unlisted: private and direct posts are never sent.
	Visibility   string
	InReplyToURI string
	// QuoteURI is the ActivityPub id of the post it quotes, "" for none.
	QuoteURI    string
	Language    string
	SpoilerText string
	Sensitive   bool
	// Text is the text as the author typed it; HTML is how the server renders it.
	Text string
	HTML string
	// AttachmentDescriptions are the alt texts of the attachments in order, "" for none.
	AttachmentDescriptions []string
	PollOptions            []string
	Hashtags               []string
	// MentionCount is how many accounts the post names.
	MentionCount int
}

// ActorSubject is the Subject of InboundActor: the profile of a remote actor as the server would
// store it, once it changed. It holds no bytes of the images and nothing of a local account.
type ActorSubject struct {
	ActorURI string
	Domain   string
	// Username is the actor's preferredUsername.
	Username string
	// New says that the actor is not stored yet, whose drop is taken for a flag.
	New bool
	// DisplayName is plain text; NoteHTML and the values of the fields are sanitized HTML.
	DisplayName string
	NoteHTML    string
	Fields      []ActorField
	// AvatarURL and HeaderURL are the images on the remote server, "" for none.
	AvatarURL string
	HeaderURL string
}

// ActorField is a field of a remote profile.
type ActorField struct {
	Name      string
	ValueHTML string
}

// LocalProfileSubject is the Subject of LocalProfile: the profile of a local account as an update
// would store it. The profile is public; no image is sent, only whether the update changes it.
type LocalProfileSubject struct {
	AccountURI string
	// Username is the account's local username.
	Username         string
	AccountCreatedAt time.Time
	DisplayName      string
	// Note is the bio as the user typed it; NoteHTML is how the server renders it.
	Note     string
	NoteHTML string
	Fields   []LocalProfileField
	// AvatarChanged and HeaderChanged say that the update sets, replaces, or removes the image.
	AvatarChanged bool
	HeaderChanged bool
}

// LocalProfileField is one field of a LocalProfileSubject: the value as typed and as rendered.
type LocalProfileField struct {
	Name      string
	Value     string
	ValueHTML string
}

// ProfileSubjectKey is hook.ProfileSubjectKey: the subject key of local.profile for an update of a
// profile that would store the revision.
func ProfileSubjectKey(accountID, revisionID string) string {
	return hook.ProfileSubjectKey(accountID, revisionID)
}

// SignupSubject is what signup.check sends about a sign-up. Only the plugin receives it: a decision
// holds neither of the two.
type SignupSubject struct {
	Email string
	// IP is the client's address, "" when unknown.
	IP string
}

// MediaSubject is what media.check sends about an upload once it is processed: the smallest
// image made of it and what it is, never the original file, its alt text, or anything of the account.
type MediaSubject struct {
	// Purpose is attachment, avatar, header, or emoji.
	Purpose string
	// MediaType is image, video, or audio.
	MediaType string
	// Image is the smallest still variant, of the poster or cover for video and audio; nil when
	// there is none. ImageContentType, ImageWidth, and ImageHeight describe it.
	Image            []byte
	ImageContentType string
	ImageWidth       int
	ImageHeight      int
	// Width and Height are the size of the file as uploaded, 0 for audio.
	Width, Height int
	// Duration is how long a video or audio file plays.
	Duration time.Duration
	// Animated says that the file moves: an animation or a video.
	Animated bool
}

// Answer is what a plugin returned. Outcome is checked against the hook's spec afterwards.
type Answer struct {
	Verdict hook.Outcome
	Reason  hook.Reason
	Note    string
}

// The failures of a Plugin. They carry no text of the plugin's.
var (
	// ErrPluginTimeout is a call past its deadline.
	ErrPluginTimeout = errors.New("hook: the plugin timed out")
	// ErrPluginFailed is a call that failed in any other way.
	ErrPluginFailed = errors.New("hook: the plugin failed")
	// ErrPluginInvalid is an answer outside the protocol's vocabulary, an empty one included.
	ErrPluginInvalid = errors.New("hook: the plugin's answer is not valid")
)

// Plugin is the port of one hook's plugin. Check runs outside any transaction and does not retry.
type Plugin interface {
	Check(ctx context.Context, r Request) (Answer, error)
}

// Settings reads the instance settings of the hooks at each use, so that a change applies at once.
// The composition root implements it on the instance module.
type Settings interface {
	HookMode(ctx context.Context, n hook.Name) (hook.Mode, error)
	HookOnFailure(ctx context.Context, n hook.Name) (hook.OnFailure, error)
	// HookRetention returns how long decisions stay, and how long an author may appeal.
	HookRetention(ctx context.Context) (decisions, appealWindow time.Duration, err error)
}

// HeldAccounts lists the accounts that a retention hold preserves; *moderation.Service implements it.
type HeldAccounts interface {
	HeldAccountIDs(ctx context.Context) ([]string, error)
}

// Statuses tells which statuses still have a row. A decision that points only at gone statuses can
// be removed, since the rebuild of the projection drops those statuses anyway (ADR-0147 §8).
type Statuses interface {
	ExistingStatusIDs(ctx context.Context, ids []string) ([]string, error)
}

// ListQuery filters the list of decisions. Without an Outcome the list leaves out Allow.
type ListQuery struct {
	Hook    hook.Name
	Mode    hook.Mode
	Outcome hook.Outcome
	// Before is the ID of the last decision of the previous page; "" starts at the newest.
	Before string
	Limit  int
}

// SummaryRow counts the decisions of one hook, mode, and outcome.
type SummaryRow struct {
	Hook         hook.Name
	Mode         hook.Mode
	Outcome      hook.Outcome
	Decisions    int64
	TotalLatency time.Duration
	MaxLatency   time.Duration
}

// ExpiredQuery reads one batch of the decisions past their retention, oldest first.
type ExpiredQuery struct {
	Before time.Time
	// AfterAt and AfterID are the position of the last batch; "" starts at the oldest.
	AfterAt time.Time
	AfterID string
	Limit   int
}

// Repository is the persistence port of the module.
type Repository interface {
	// InsertDecision records d and reports whether it did: false when the hook already has a
	// decision on the subject, which stands.
	InsertDecision(ctx context.Context, tx uow.Tx, d hook.Decision) (bool, error)
	// RecordBySubject returns the decision of a hook on a subject with its cancellation, outside
	// any transaction; it fails with ErrNotFound.
	RecordBySubject(ctx context.Context, n hook.Name, subjectKey string) (hook.Record, error)
	// RecordTx returns a decision with its cancellation inside tx; it fails with ErrNotFound.
	RecordTx(ctx context.Context, tx uow.Tx, id string) (hook.Record, error)
	// InsertDecisionStatus records that the decision had an effect on the status; a second
	// record does nothing.
	InsertDecisionStatus(ctx context.Context, tx uow.Tx, decisionID, statusID string) error
	// InsertOverride records a cancellation and reports whether it did: false when the decision
	// is already cancelled.
	InsertOverride(ctx context.Context, tx uow.Tx, o hook.Override) (bool, error)
	// ListRecords returns the decisions that q selects with their cancellations, newest first.
	ListRecords(ctx context.Context, q ListQuery) ([]hook.Record, error)
	// Summarize counts the decisions made at or after since.
	Summarize(ctx context.Context, since time.Time) ([]SummaryRow, error)
	// ListExpired returns one batch with the statuses of each decision in StatusIDs.
	ListExpired(ctx context.Context, q ExpiredQuery) ([]hook.Expired, error)
	// ListSensitivityMarks returns inside tx the statuses of the mark_sensitive decisions of
	// ModeEnforce that no moderator cancelled.
	ListSensitivityMarks(ctx context.Context, tx uow.Tx) ([]SensitivityMark, error)
	// DecisionIDsOfAccount returns up to limit decisions of an account inside tx.
	DecisionIDsOfAccount(ctx context.Context, tx uow.Tx, accountID string, limit int) ([]string, error)
	// DeleteDecisions deletes the decisions with their statuses, cancellations, and appeals.
	DeleteDecisions(ctx context.Context, tx uow.Tx, ids []string) error

	// InsertAppeal records an appeal and reports whether it did: false when the decision already
	// has one.
	InsertAppeal(ctx context.Context, tx uow.Tx, a hook.Appeal) (bool, error)
	// AppealTx returns an appeal with its decision and review inside tx; it fails with
	// ErrAppealNotFound.
	AppealTx(ctx context.Context, tx uow.Tx, id string) (hook.AppealRecord, error)
	// Appeal returns an appeal with its decision and review; it fails with ErrAppealNotFound.
	Appeal(ctx context.Context, id string) (hook.AppealRecord, error)
	// AppealsByID returns the appeals of ids that exist, by ID, as Appeal returns one, with one query.
	AppealsByID(ctx context.Context, ids []string) (map[string]hook.AppealRecord, error)
	// AppealOfDecision returns the appeal of a decision; it fails with ErrAppealNotFound.
	AppealOfDecision(ctx context.Context, decisionID string) (hook.AppealRecord, error)
	// ListAppeals returns the appeals that q selects, newest first.
	ListAppeals(ctx context.Context, q AppealQuery) ([]hook.AppealRecord, error)
	// InsertAppealDecision records the review of an appeal and reports whether it did: false when
	// the appeal already has one.
	InsertAppealDecision(ctx context.Context, tx uow.Tx, d hook.AppealDecision) (bool, error)
	// InsertExemption records that the hook no longer reviews the account; a second record does
	// nothing.
	InsertExemption(ctx context.Context, tx uow.Tx, e hook.Exemption) error
	// Exempt reports whether the hook no longer reviews the account.
	Exempt(ctx context.Context, n hook.Name, accountID string) (bool, error)
	// DeleteAppealsOfAccount deletes the appeals of an account with their reviews, and its
	// exemptions.
	DeleteAppealsOfAccount(ctx context.Context, tx uow.Tx, accountID string) error
}

// AppealQuery filters the list of appeals.
type AppealQuery struct {
	// Pending keeps the appeals that no moderator has decided.
	Pending bool
	// Outcome keeps the appeals that a moderator decided with it; "" keeps every one.
	Outcome hook.AppealOutcome
	// Before is the ID of the last appeal of the previous page; "" starts at the newest.
	Before string
	Limit  int
}

// SensitivityMark is a status that a mark_sensitive decision in force shows as sensitive.
type SensitivityMark struct {
	StatusID   string
	DecisionID string
}

// ErrNotFound reports an unknown decision.
var ErrNotFound = kernel.NotFound("hook: decision not found")

// ErrAppealNotFound reports an unknown appeal, or a decision that is not the account's.
var ErrAppealNotFound = errors.New("hook: appeal not found")

// ErrAlreadyAppealed reports a second appeal of one decision.
var ErrAlreadyAppealed = errors.New("hook: the decision is already appealed")

// ErrAppealDecided reports a review of an appeal that a moderator decided otherwise.
var ErrAppealDecided = errors.New("hook: the appeal is already decided")

// ErrNotOverridable reports a decision that a moderator cannot cancel from the list.
var ErrNotOverridable = errors.New("hook: the decision cannot be overridden")

// ErrAlreadyOverridden reports a decision that is already cancelled, to OverrideTx; Override
// answers such a decision as it is.
var ErrAlreadyOverridden = errors.New("hook: the decision is already overridden")

// ErrRetryLater reports a failed call of a hook whose failure behaviour is retry: no decision was
// recorded, the attempt counts in the metrics and the job's log, and the job's next run calls the
// plugin again. The caller returns it from the job.
var ErrRetryLater = errors.New("hook: the plugin failed; the job runs again")

// Call is one question of a module to a hook.
type Call struct {
	Hook hook.Name
	// SubjectKey identifies the subject for the hook; a job that runs again passes the same one.
	SubjectKey string
	// AccountID is the account the subject belongs to, "" when there is none. Holds and account
	// erasures go by it.
	AccountID string
	// Subject is the hook's description of the subject, for the plugin.
	Subject any
	// Observed are the verdicts that the module does not act on even in enforce, such as a reject of
	// signup.check while hook_signup_check_reject is off. Such a verdict is recorded in observe, as
	// what it is: an answer with no effect, which no moderator can cancel and the counts do not take
	// for something the hook stopped.
	Observed []Outcome
}

// Result is what Decide returns, which the module carries into its transaction.
type Result struct {
	// DecisionID is "" when no decision exists: the hook is not configured, or its mode is off.
	DecisionID string
	Hook       hook.Name
	SubjectKey string
	// Effect is what the module acts on: Allow unless the decision is in force.
	Effect hook.Outcome
	// Reason is the reason of the verdict, for a report the module files; its Note is the comment.
	Reason hook.Reason
	Note   string
	// DecidedAt is when the decision was made, zero when none exists; an appeal window runs
	// from it.
	DecidedAt time.Time
}

// Gate is all that the modules that own a subject see of this module.
type Gate interface {
	// Configured reports whether the hook has a plugin. A module may skip building a costly
	// Subject when it has none.
	Configured(n hook.Name) bool
	// Active reports whether Decide would ask about anything: the hook has a plugin and its mode is
	// not off. A module checks it before what it reads only to ask, so a hook that is off adds no
	// read to its path. A hook with no plugin costs one map lookup.
	Active(ctx context.Context, n hook.Name) (bool, error)
	// Decide returns the decision on c, calling the plugin only if none is recorded. Call it
	// before the transaction. A hook with no plugin costs one map lookup. It fails with
	// ErrRetryLater as above.
	Decide(ctx context.Context, c Call) (Result, error)
	// Recorded returns the decision recorded on a subject without calling any plugin, for a module
	// that acts on a decision later than it asked: media.check asks when an upload is processed, and
	// the post that attaches it acts on the answer. The Result has no DecisionID when the hook has no
	// plugin or nothing is recorded; a cancelled decision has the effect Allow.
	Recorded(ctx context.Context, n hook.Name, subjectKey string) (Result, error)
	// LinkStatus records inside tx that the decision had an effect on a status, the source of the
	// rebuild of status_sensitivity_overrides.
	LinkStatus(ctx context.Context, tx uow.Tx, decisionID, statusID string) error
	// Applied records inside tx that the module acted on r: an audit log entry with the system as
	// the actor when the effect leaves state, and nothing otherwise (ADR-0147 §11).
	Applied(ctx context.Context, tx uow.Tx, r Result) error
}

// InboundStatusSubject is what inbound.status sends about a received post or a new revision of one.
// It holds the post as the remote server sent it and how many local accounts it names, and nothing
// of a local post or a local account.
type InboundStatusSubject struct {
	// ActivityType is the type of the activity that carried the post: Create or Update.
	ActivityType string
	StatusURI    string
	StatusURL    string
	AuthorURI    string
	AuthorDomain string
	// Visibility is public, unlisted, private, or direct.
	Visibility string
	// AnyLocalFollower says whether a local account follows the author, for the plugin to weigh.
	AnyLocalFollower bool
	InReplyToURI     string
	SpoilerText      string
	Sensitive        bool
	PublishedAt      time.Time
	Bodies           []InboundStatusBody
	Attachments      []InboundStatusAttachment
	PollOptions      []string
	Hashtags         []string
	// MentionCount is how many accounts the post names, and LocalMentionCount how many of them are local.
	MentionCount      int
	LocalMentionCount int
}

// InboundStatusBody is the text of a post in one language, as sanitized HTML.
type InboundStatusBody struct {
	Language string
	HTML     string
}

// InboundStatusAttachment is a media attachment by its remote URL; the server sends no bytes of it.
type InboundStatusAttachment struct {
	Type        string
	URL         string
	ContentType string
	Description string
}

// Domain events of the module.
const (
	// EventDecisionApplied follows an automated effect that left state, in its transaction.
	EventDecisionApplied = "hook.decision_applied"
	// EventDecisionOverridden follows a moderator's cancellation, in its transaction.
	EventDecisionOverridden = "hook.decision_overridden"
	// EventFailing follows the opening of a hook's circuit breaker.
	EventFailing = "hook.failing"
)

// DecisionApplied says that a module acted on a decision and left state. AuditID identifies the
// audit log entry; Label is the target label of that entry.
type DecisionApplied struct {
	DecisionID string
	Label      string
	AuditID    string
	At         time.Time
}

// EventType implements uow.Event.
func (DecisionApplied) EventType() string { return EventDecisionApplied }

// DecisionOverridden says that a moderator cancelled a decision. ByUserID is "" for the CLI.
type DecisionOverridden struct {
	DecisionID string
	Label      string
	ByUserID   string
	AuditID    string
	At         time.Time
}

// EventType implements uow.Event.
func (DecisionOverridden) EventType() string { return EventDecisionOverridden }

// Failing says that calls of a hook keep failing, which the moderators are told once a day.
type Failing struct {
	Hook hook.Name
	At   time.Time
}

// EventType implements uow.Event.
func (Failing) EventType() string { return EventFailing }
