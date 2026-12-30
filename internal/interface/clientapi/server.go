// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/i18n"
)

// BasePath is the path prefix of every client API endpoint, the server URL of api/openapi.yaml.
const BasePath = "/api/v1"

// Options configure a Server.
type Options struct {
	// Host is the domain that serves the instance.
	Host string
	// AccountDomain is the domain of local handles (@alice@AccountDomain) when it differs
	// from Host; "" means Host.
	AccountDomain string
	// Origin is the origin at which browsers reach the server's own pages, for the links that
	// responses carry to them (Account.url of a local account, Status.url of a local status,
	// StatusTag.url); "" means https://Host. The ActivityPub ids stay under https://Host.
	Origin string
	// WebOrigin is the origin of the web client, which the payment provider's checkout and
	// portal return to (supporters.go); "" means Origin.
	WebOrigin string
	// SoftwareVersion is the server version.
	SoftwareVersion string
	// SourceURL is where users get the server's source code, an https URL or a mailto: address (ADR-0011).
	SourceURL string
	// StatusPageURL is the address of the instance's status page, "" for none (ADR-0088 §20).
	StatusPageURL string
	// ServerHealth answers GET /instance/health (ADR-0088 §15); nil answers it as unavailable.
	ServerHealth HealthCheck
	// Instance reads the instance settings and texts; nil reads every setting as its default
	// and no text.
	Instance InstanceInfo
	// Overview reads the counts and the operators for GET /instance/overview; nil leaves both
	// out.
	Overview OverviewReader
	// Documents reads the rendered documents for GET /instance/documents/{kind}; nil answers
	// 404 to it.
	Documents InstanceDocuments
	// InstanceThumbnail returns the image that represents the instance (the thumbnail setting)
	// for a reader of locale, for Instance.thumbnail; nil, or a nil image, leaves it out.
	InstanceThumbnail func(ctx context.Context) (*InstanceImage, error)
	// MediaImage returns the image of a media setting's value (preview_image, thumbnail) for the
	// admin settings: the large still variant of the media file, nil when it is not a processed
	// image; nil leaves the image out.
	MediaImage func(ctx context.Context, mediaID string) (*InstanceImage, error)
	// ResourceMetadataURL is the URL of the protected resource metadata (RFC 9728), which the
	// WWW-Authenticate challenge of a 401 response names as resource_metadata; "" leaves it out.
	ResourceMetadataURL string
	// SendsEmail tells whether the instance sends email (the setting mail is not none), for
	// Instance.sends_email.
	SendsEmail bool

	// Authenticator authenticates bearer access tokens; nil accepts none.
	Authenticator Authenticator
	// Accounts reads accounts.
	Accounts Accounts
	// RemoteProfiles reads the profile pages of remote accounts for Account.url; nil links
	// remote accounts to their uri.
	RemoteProfiles RemoteProfiles
	// VerifiedLinks reads the verified links of local profiles for ProfileField.verified_at; nil
	// verifies none.
	VerifiedLinks VerifiedLinks
	// AccountSearch is the search of accounts by name (searchAccounts); nil finds none.
	AccountSearch AccountSearch
	// AccountSuggestions suggests accounts to follow (listAccountSuggestions); nil suggests
	// none.
	AccountSuggestions AccountSuggester
	// TagSearch is the prefix search of hashtags (searchTags); nil finds none.
	TagSearch TagSearch
	// Resolver fetches unknown remote accounts for lookupAccount's resolve; nil resolves none
	// (lookups find only stored accounts).
	Resolver AccountResolver
	// StatusResolver finds and fetches the posts of lookupStatus; nil finds none (404).
	StatusResolver StatusResolver
	// Profiles changes the viewer's profile.
	Profiles Profiles
	// Aliases reads and changes the viewer's aliases (ADR-0089); nil answers their operations
	// 404.
	Aliases AccountAliases
	// Posting reads what the viewer's restrictions let them post, for CredentialAccount; nil
	// presents every account as unrestricted.
	Posting PostingPolicy
	// PostCounts reads the count of the viewer's own posts, for CredentialAccount; nil
	// presents it as 0.
	PostCounts PostCounts
	// Preferences reads and changes the viewer's preferences.
	Preferences UserPreferences
	// Badges reads the role badges that users show on their profiles and changes the viewer's
	// choice of them (ADR-0070); nil shows none and answers updateBadgeChoice 404.
	Badges RoleBadges
	// AutoDelete reads and replaces the viewer's automatic deletion of their old posts (FR-118);
	// nil answers its operations 404.
	AutoDelete AutoDeletePolicies
	// DraftSchedules reads the schedules of drafts that the scheduled_status_failed notifications
	// name (ADR-0156 §8); nil presents those notifications without scheduled_status_failure.
	DraftSchedules DraftScheduleReader
	// TwoFactor runs the viewer's two-factor authentication; nil answers its operations 404.
	TwoFactor TwoFactorSettings
	// Passkeys runs the viewer's passkeys; nil answers their operations 404.
	Passkeys PasskeySettings
	// LinkedIdentities runs the viewer's accounts at external login providers; nil answers
	// their operations 404.
	LinkedIdentities LinkedIdentitySettings
	// AuthorizedApps runs the viewer's authorized OAuth apps; nil answers their operations 404.
	AuthorizedApps AuthorizedApps
	// SignedInBrowsers runs the browsers signed in to the viewer's account; nil answers their
	// operations 404.
	SignedInBrowsers SignedInBrowsers
	// OAuthApps runs the OAuth apps that the viewer registers; nil answers their operations 404.
	OAuthApps OAuthAppSettings
	// Media runs the media use cases and presents profile images; nil serves no media
	// operation (they fail with 500) and presents no images.
	Media MediaFiles
	// UploadBudget bounds the bytes of the media uploads being received at once; an upload
	// that does not fit is refused with 503 and Retry-After. Zero is DefaultUploadBudget.
	UploadBudget int64
	// Graph reads and changes follows, blocks, and mutes.
	Graph Graph
	// Subscriptions runs the viewer's subscriptions to new posts; nil answers their operations
	// 404 and presents Relationship.notify false.
	Subscriptions PostSubscriptions
	// ThreadMutes mutes and unmutes the threads of statuses for the viewer and presents
	// Status.muted; nil answers their operations 404 and presents Status.muted false.
	ThreadMutes ThreadMutes
	// Notifications runs the use cases of the viewer's notifications.
	Notifications Notifications
	// NotificationPreferences reads and changes the viewer's notification settings; nil answers
	// their operations 404.
	NotificationPreferences NotificationPreferences
	// NotificationPolicies reads and changes the viewer's notification policy and runs the
	// requests of the filtered notifications; nil answers their operations 404.
	NotificationPolicies NotificationPolicies
	// Push runs the Web Push subscription use cases and gives Instance.push_server_key; nil
	// sends no Web Push.
	Push WebPush
	// Statuses posts, edits, and deletes statuses; StatusReader presents them; Interactions
	// boosts, favourites, bookmarks, and pins them (the statuses operations).
	Statuses     Statuses
	StatusReader StatusReader
	Interactions Interactions
	// Articles writes the viewer's articles and previews their bodies (the articles operations);
	// nil answers them 404.
	Articles Articles
	// Drafts runs the viewer's drafts and scheduled posts (the drafts operations); nil answers
	// them 404.
	Drafts Drafts
	// InteractionRequests lists and answers the requests of interactions with the viewer's
	// statuses (the interaction requests operations); nil lists none and answers 404.
	InteractionRequests InteractionRequests
	// Translations translates statuses on a reader's request (translateStatus); nil answers that
	// no provider is available.
	Translations Translations
	// Threads starts fetching the remote parts of a thread that a viewer opens (getStatusContext);
	// nil fetches none.
	Threads ThreadFetcher
	// Outboxes starts fetching the recent posts of a remote account whose profile a logged-in
	// viewer opens (the first page of listAccountStatuses); nil fetches none.
	Outboxes OutboxFetcher
	// Timelines reads the timelines, and TimelineReader the statuses they list.
	Timelines      Timelines
	TimelineReader TimelineReader
	// Lists keeps the viewer's lists and reads their timelines; nil answers their operations
	// with 404.
	Lists Lists
	// FollowedTags keeps the hashtags that the viewer follows; nil answers their operations with
	// 404, and lists none.
	FollowedTags FollowedTags
	// KeywordFilters keeps the viewer's keyword filters; nil answers their operations with 404.
	KeywordFilters KeywordFilters
	// StatusFilters judges the statuses that the timelines, threads, notifications, and streams
	// show against their viewers' keyword filters; nil judges none.
	StatusFilters StatusFilters
	// FeaturedTags keeps the hashtags that accounts feature on their profiles; nil answers the
	// change with 404, and lists none.
	FeaturedTags FeaturedTags
	// Conversations reads and keeps the viewer's direct messages by conversation and tells the
	// streams how a conversation shows; nil answers their operations with 404 and streams no
	// conversation events.
	Conversations Conversations
	// TimelineLanguages returns the languages that a user's timelines show, none for every
	// language (FR-208); nil shows every language.
	TimelineLanguages func(ctx context.Context, userID string) ([]string, error)
	// Streams opens the subscriptions of the streaming endpoint; nil answers it with 503.
	// HomeEntries tells the streams whether a home timeline lists a new entry; nil streams no
	// home timeline entries. EntryLists tells them which lists of the viewer list such an
	// entry; nil streams no list_update events. DeletedAudience tells the streams, of every
	// kind, whom to tell of a deleted status; nil streams no delete events. StreamHeartbeat
	// overrides DefaultStreamHeartbeat when positive, and StreamWriteTimeout
	// DefaultStreamWriteTimeout.
	Streams            stream.Subscriber
	HomeEntries        HomeEntries
	EntryLists         EntryLists
	DeletedAudience    DeletedAudience
	StreamHeartbeat    time.Duration
	StreamWriteTimeout time.Duration
	// TimelineStreams opens the subscriptions of the streams of the local and federated
	// timelines, and PublicEntries tells them whether those timelines list a new entry; nil for
	// either answers them with 503.
	TimelineStreams stream.TimelineSubscriber
	PublicEntries   PublicEntries
	// Permissions reads the permissions of the viewer's roles, which the admin operations need
	// (admin.go); nil grants none. InstanceHealth reads and clears the health of remote servers,
	// and DeadJobs lists and requeues the dead jobs, for the admin operations; Queue reads the
	// rest of the queue dashboard (admin_jobs.go, ADR-0004).
	Permissions    Permissions
	InstanceHealth InstanceHealth
	// DeliveryLog lists the deliveries to a remote server and reveals the masked fields of one
	// (admin_deliveries.go); nil answers them with 404.
	DeliveryLog DeliveryLog
	DeadJobs    queue.DeadJobs
	Queue       QueueDashboard
	// Moderation runs the moderators' use cases on domain actions and reports for the admin
	// operations (admin_moderation.go); UserAccounts presents the moderator of a report by
	// account, and nil leaves it out.
	Moderation   Moderation
	UserAccounts UserAccounts
	// AccountModeration runs the moderators' use cases on the actions on accounts for the admin
	// operations (admin_account_actions.go).
	AccountModeration AccountModeration
	// AccountAdmin runs the account management of the admin operations, and AccountReports
	// reads the reports of an account for its details (admin_accounts.go).
	AccountAdmin   AccountAdmin
	AccountReports AccountReports
	// PasswordResetLinks issues the password reset links that administrators hand to users
	// (admin_accounts.go); nil answers 404 to the operation.
	PasswordResetLinks PasswordResetLinks
	// OwnModeration reads the actions on the viewer's own account, for GET /moderation/actions
	// and the moderation notices (moderation.go); nil leaves the action out of the notices.
	OwnModeration OwnModeration
	// OwnAppeals files the viewer's appeals of the actions on their account and reads the action
	// of an appeal_decided notice (appeals.go); nil refuses appeals with 404 and leaves the action
	// out of those notices. AppealModeration runs the moderators' use cases on the appeals
	// (admin_appeals.go) and counts the pending ones for GET /admin/counts.
	OwnAppeals       OwnAppeals
	AppealModeration AppealModeration
	// OwnAccount deletes the viewer's own account (own_account.go); nil refuses it with 404.
	OwnAccount OwnAccount
	// VerificationEmails sends the viewer a new verification email (own_account.go); nil, or
	// SendsEmail false, answers 404.
	VerificationEmails VerificationEmails
	// Exports runs the viewer's data exports (own_account.go); nil refuses them with 404.
	Exports Exports
	// Imports writes the viewer's CSV exports and runs the CSV imports (data_import.go); nil
	// refuses them with 404.
	Imports Imports
	// ProfileRestrictions hides the accounts whose profiles moderation hides (profile_view)
	// from everyone but themselves; nil hides none. Moderators see them through the admin
	// operations.
	ProfileRestrictions ProfileRestrictions
	// AuditLog lists the audit log for the admin operations (admin_audit.go).
	AuditLog AuditLog
	// Announcements runs the server-wide announcements (announcements.go): the users' list and
	// reads, the admin operations, and the announcements of the streams; nil lists none, answers
	// 404 to the others, and streams none.
	Announcements Announcements
	// Rules runs the use cases of the instance rules: the admin operations (admin_rules.go)
	// and the rules of GET /instance, which lists none when it is nil.
	Rules InstanceRules
	// LinkCardDomainRules runs the rules of the link card crawler (admin_link_card_domains.go); nil
	// answers 404.
	LinkCardDomainRules LinkCardDomainRules
	// LinkCards reads the link card of a URL and has it fetched again (admin_link_cards.go); nil
	// answers 404.
	LinkCards LinkCards
	// DomainAllows runs the allowlist of federation and the impact of switching to it
	// (admin_domain_allows.go); nil answers 404.
	DomainAllows DomainAllows
	// InstanceTexts reads and writes the instance texts for the admin operations
	// (admin_instance_texts.go).
	InstanceTexts InstanceTexts
	// TermsPath and PrivacyPolicyPath are the paths, on Origin, of the web client's pages of the
	// terms of service and the privacy policy, for Instance.terms_url and Instance.privacy_policy_url;
	// empty leaves the link out.
	TermsPath, PrivacyPolicyPath string
	// CommerceDisclosurePath is the path, on Origin, of the web client's page of the commerce
	// disclosures, for Instance.commerce_disclosure_url; empty leaves the link out.
	CommerceDisclosurePath string
	// CustomEmojis runs the custom emoji of the picker and the admin operations
	// (admin_custom_emojis.go); nil answers an empty picker and 404 to the admin operations.
	CustomEmojis CustomEmojis
	// CustomEmojiMaxBytes is the largest image of a local emoji as uploaded, for GET /instance; 0
	// leaves it out.
	CustomEmojiMaxBytes int64
	// CustomEmojiRequests runs the requests of the holders of create_custom_emojis and their
	// own emoji (ADR-0070); nil answers those operations 404.
	CustomEmojiRequests CustomEmojiRequests
	// HookDecisions runs the decisions of /admin/hook_decisions and says which hooks GET /instance
	// states (admin_hook_decisions.go); nil answers 404 to those operations.
	HookDecisions HookDecisions
	// DroppedActivities says until when cancelling a drop of an inbound hook runs the activity
	// again (admin_hook_decisions.go); nil counts from the time of the decision.
	DroppedActivities DroppedActivities
	// HookAppeals runs the appeals of the posts that the decision hook local.status refused, and
	// the deadline that the refusal states (hook_appeals.go); nil answers 404 to the appeals.
	HookAppeals HookAppeals
	// ErrorGroups runs the error groups of /admin/error_groups and presents the data of the
	// webhook events error_group.* (admin_errors.go); nil answers 404 to those operations.
	ErrorGroups ErrorGroups
	// Webhooks runs the admin operations on the instance's webhooks (admin_webhooks.go); nil
	// answers 404 to them.
	Webhooks Webhooks
	// WebhookReads are the reads in a transaction behind the data of the webhook messages
	// (webhook_data.go); without them the presenter methods fail.
	WebhookReads WebhookReads
	// Relays runs the admin operations on the relays (admin_relays.go); nil answers 404 to
	// them.
	Relays Relays
	// Refetches queues the refetch of remote posts (admin_refetch.go); nil answers 404 to its
	// operations.
	Refetches Refetches
	// BillingImports reads and starts the billing imports (admin_billing_imports.go); nil
	// answers 404 to their operations.
	BillingImports BillingImports
	// Costs records the instance's costs and totals them (admin_finance.go); nil answers 404 to
	// their operations.
	Costs Costs
	// ExchangeRates lists and records the exchange rates (admin_exchange_rates.go); nil answers
	// 404 to their operations.
	ExchangeRates ExchangeRates
	// Income totals the instance's income and lists its money movements (income.go); nil
	// answers 404 to their operations.
	Income Income
	// FundingMeters measures the funding meter of GET /instance (funding_meter.go); nil shows
	// none.
	FundingMeters FundingMeters
	// Supporters runs the supporter program, its plans, and their subscriptions
	// (admin_supporters.go); nil answers 404 to their operations and a disabled program.
	Supporters Supporters
	// Payments reads the state of the payment provider and reconciles with it
	// (admin_payments.go); nil, without a provider, answers 404 to their operations.
	Payments Payments
	// OwnSupporters runs the users' own subscriptions and the supporter list (supporters.go);
	// nil answers 404 to their operations.
	OwnSupporters OwnSupporters
	// Tips runs the tips (tips.go); nil answers 404 to their operations and no tips.
	Tips Tips
	// Themes reads and replaces the instance theme for the admin operations and Instance.theme
	// (admin_theme.go); nil answers no theme and 404 to the admin operations.
	Themes Themes
	// BrandImages checks, sets, and clears the instance's icon and logos for the admin operations
	// and Instance.icon / logo / logo_dark (admin_brand.go); nil answers none and 404 to the admin
	// operations.
	BrandImages BrandImages
	// Closures reads, announces, and withdraws the service closure for the admin operations and
	// Instance.closure (admin_closure.go); nil answers no closure and 404 to the admin operations.
	Closures ServiceClosures
	// ClosureEvents reads the service closure events that the notifications tell of
	// (Notification.service_closure); nil leaves it out.
	ClosureEvents ClosureEvents
	// ThemeStylesheetPath returns the path, on Origin, of a theme revision's stylesheet
	// (web.ThemeStylesheetPath); nil leaves the stylesheet URLs and Instance.theme out.
	ThemeStylesheetPath func(revisionID string) string
	// Roles lists, grants, and revokes the roles of users for the admin operations
	// (admin_roles.go).
	Roles Roles
	// Reports files the reports of local users (reports.go).
	Reports Reports
	// FiledReports reads the reports that the viewer filed (listOwnReports) and that their
	// report_resolved notifications tell of; nil leaves the report out of the notifications.
	FiledReports FiledReports
	// Severances reads the follows that the viewer's relationships_severed notifications tell
	// of; nil leaves them out of the notifications.
	Severances Severances
	// Moves reads the moves of accounts (ADR-0089): the target that an account's own endpoints
	// show as moved, and the moves that account_moved and admin_account_moved tell of; nil shows
	// none.
	Moves AccountMoves
	// LocalMoves moves the viewer's own account and cancels its move, and MoveConfirmations
	// checks the password or passkey that confirms a move (ADR-0089); nil for either serves no
	// move (404).
	LocalMoves        LocalMoves
	MoveConfirmations MoveConfirmations
	// ReportCounts and RegistrationCounts count what awaits the moderators (admin_counts.go);
	// nil leaves the count out.
	ReportCounts       ReportCounts
	RegistrationCounts RegistrationCounts
	// Registrations runs the registration review (admin_registrations.go).
	Registrations Registrations
	// SignupBlocks runs the sign-up block list (admin_signup_blocks.go).
	SignupBlocks SignupBlocks
	// DomainListSubscriptions runs the subscriptions to domain block lists
	// (admin_domain_list_subscriptions.go).
	DomainListSubscriptions DomainListSubscriptions
	// Settings reads and changes the instance settings (admin_settings.go).
	Settings InstanceSettings
	// SingleUserAccount finds the operator's account of a one-person server, which GET /instance
	// presents (ADR-0152 §7); nil presents none.
	SingleUserAccount SingleUserAccount
	// SignInLimit reads the limit of registration and sign-in to the login providers, for
	// GET /instance and the count of those it affects (admin_settings.go); nil means no limit.
	SignInLimit SignInLimit
	// Invites runs the invites (admin_invites.go); SignUpPath is the path, on Origin, of the
	// registration page that AdminInvite.url and OwnInvite.url open with the code filled in.
	Invites    Invites
	SignUpPath string
	// OwnInvites runs the invites that members create (invites.go); nil answers 404.
	OwnInvites OwnInvites
	// OAuthClients runs the OAuth clients and the denied hosts of client metadata documents
	// (admin_oauth_clients.go).
	OAuthClients OAuthClients
	// LoginProviders runs the external login providers (admin_login_providers.go); nil answers
	// 404 to their operations.
	LoginProviders LoginProviders
	// FullTextSearch is the full-text search of statuses (instance.go, status_search.go); nil with
	// search = none, which GET /instance tells the clients and searchStatuses answers with a 404.
	FullTextSearch FullTextSearch
	// Voice runs the voice chat rooms (voice.go); nil, while the voice chat is off, answers 404
	// to their operations.
	Voice VoiceRooms
	// StatusVoiceRooms reads the voice chat rooms that statuses link to, for Status.voice_room
	// (status_voice_rooms.go); nil, while the voice chat is off, gives no status one.
	StatusVoiceRooms StatusVoiceRooms
	// Events runs the events of the local users (events.go); nil answers 404 to their operations.
	Events Events
	// EventBoards lists and takes the posts of the boards of the events (events_board.go); nil
	// answers 404 to their operations.
	EventBoards EventBoards
	// EventModeration reports the events, cancels them for the moderators, and reads their
	// records for the reports (admin_events.go); nil reports no event.
	EventModeration EventModeration
	// VoiceModeration reports the rooms, ends them for the moderators, and reads their records
	// for the reports (admin_voice.go), with the voice chat off too; nil reports no room.
	VoiceModeration VoiceModeration
	// VoiceStreams opens the subscriptions of the room streams (voice_stream.go); nil answers them
	// with 503. VoiceStreamHeartbeat overrides DefaultVoiceStreamHeartbeat when positive.
	VoiceStreams         stream.RoomSubscriber
	VoiceStreamHeartbeat time.Duration
	// Idempotency keeps the answers to the requests with an Idempotency-Key for
	// IdempotencyWindow (idempotency.go); nil keeps none, and the key is only checked.
	Idempotency kernel.KeyValueStore
	// IdempotencySecret returns the HMAC-SHA256 key (32 bytes or more) of the fingerprints of
	// the requests kept in Idempotency, which may hold a password: every process needs the same.
	// It is called on the first request with a key, and again after a failure. nil keys them
	// with a random key of the process.
	IdempotencySecret func(ctx context.Context) ([]byte, error)
	// RateLimiter applies AnonymousLimit and AccountLimit; nil applies no limit.
	RateLimiter *kernel.RateLimiter
	// These override the package's limits of the same names when their Max is set.
	AnonymousLimit    kernel.Limit
	AccountLimit      kernel.Limit
	PostLimit         kernel.Limit
	UploadLimit       kernel.Limit
	StatusSearchLimit kernel.Limit
	ResolveLimit      kernel.Limit
	ReportLimit       kernel.Limit
	// ClientLimit returns the limit that the administrator put on the client with the public
	// client_id, on top of the per-account limit: the requests of all its users share it
	// (ADR-0090 §7). nil, or false, leaves a client unlimited, which is the default.
	ClientLimit func(ctx context.Context, clientID string) (kernel.Limit, bool)

	// Locales resolves the locale of problem documents (ADR-0009 §2). Its UserLocale step
	// finds the authenticated user with ViewerFrom.
	Locales *i18n.Resolver
	// RequestID returns the ID of the request in ctx, echoed in problem documents; nil omits it.
	RequestID func(ctx context.Context) string
	// Logger logs unexpected errors; nil means slog.Default().
	Logger *slog.Logger
	// Meter records my.stream.connections (ADR-0055 §3); nil records nothing. The HTTP
	// metrics of every operation are recorded around the Router.
	Meter kernel.Meter
	// Tracer records a span of HeartbeatSpan for each heartbeat check of the open streams; nil
	// records nothing. The spans of the requests are started around the Router.
	Tracer kernel.Tracer
	// ErrorReporter receives the errors behind a 500 answer (ADR-0103 §2) and those that the web
	// client reports (client_errors.go); nil drops them.
	ErrorReporter kernel.ErrorReporter
	// ClientErrorLimit overrides the package's ClientErrorLimit when its Max is set.
	ClientErrorLimit kernel.Limit
	// UXMeasurements counts the UX measurements that the web client reports and sums them for
	// /admin/ux_measurements (client_measurements.go); nil drops the reports and answers 404 to
	// the admin operation.
	UXMeasurements UXMeasurements
	// ClientMeasurementLimit overrides the package's ClientMeasurementLimit when its Max is set.
	ClientMeasurementLimit kernel.Limit
}

// Server implements the generated StrictServerInterface by calling application use cases.
type Server struct {
	o Options
	// streams counts the open streams.
	streams kernel.UpDownCounter
	// signals counts the signals that the open streams handled.
	signals kernel.Counter
	// home decides which user streams of the process check a new home entry.
	home *homeGate
	// deleted decides which streams of the process, of every kind, send the deletion of a status.
	deleted *audienceGate
	// edited decides which streams of the process, of every kind, send the edit of a status that
	// they are not told of as a mentioned account.
	edited *audienceGate
	// changed decides which streams of the process, of every kind, send a status whose reactions,
	// counts, or link card changed.
	changed *audienceGate
	// shared reads the status of a signal once for the streams of the process, of every kind.
	shared *sharedStatuses
	// monitor checks the tokens of the open streams of the process on every heartbeat; nil
	// leaves each stream to check its own.
	monitor *streamMonitor
	// public shares the decision and the presentation of a new entry between the streams of the
	// public timelines of the process.
	public *publicDispatch
	// idempotencyKey holds the key of IdempotencySecret once it is loaded.
	idempotencyKey idempotencySecret
	// uploads holds the bytes of the media uploads being received, out of uploadBudget.
	uploads      *semaphore.Weighted
	uploadBudget int64
}

var _ StrictServerInterface = (*Server)(nil)

// New returns a Server on o.
func New(o Options) *Server {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	o.Tracer = kernel.TracerOrNop(o.Tracer)
	if o.RequestID == nil {
		o.RequestID = func(context.Context) string { return "" }
	}
	if o.AnonymousLimit.Max == 0 {
		o.AnonymousLimit = AnonymousLimit
	}
	if o.AccountLimit.Max == 0 {
		o.AccountLimit = AccountLimit
	}
	if o.PostLimit.Max == 0 {
		o.PostLimit = PostLimit
	}
	if o.UploadLimit.Max == 0 {
		o.UploadLimit = UploadLimit
	}
	if o.StatusSearchLimit.Max == 0 {
		o.StatusSearchLimit = StatusSearchLimit
	}
	if o.ResolveLimit.Max == 0 {
		o.ResolveLimit = ResolveLimit
	}
	if o.ReportLimit.Max == 0 {
		o.ReportLimit = ReportLimit
	}
	if o.ClientErrorLimit.Max == 0 {
		o.ClientErrorLimit = ClientErrorLimit
	}
	if o.ClientMeasurementLimit.Max == 0 {
		o.ClientMeasurementLimit = ClientMeasurementLimit
	}
	if o.Authenticator == nil {
		o.Authenticator = noTokens{}
	}
	if o.UploadBudget <= 0 {
		o.UploadBudget = DefaultUploadBudget
	}
	meter := kernel.MeterOrNop(o.Meter)
	s := &Server{o: o, streams: meter.UpDownCounter(StreamConnections), signals: meter.Counter(StreamSignals),
		home: newHomeGate(), deleted: newAudienceGate(), edited: newAudienceGate(), changed: newAudienceGate(), shared: newSharedStatuses(), public: newPublicDispatch(),
		uploads: semaphore.NewWeighted(o.UploadBudget), uploadBudget: o.UploadBudget}
	if b, ok := o.Authenticator.(bearerBatch); ok {
		every := o.StreamHeartbeat
		if every <= 0 {
			every = DefaultStreamHeartbeat
		}
		s.monitor = newStreamMonitor(s, b, every)
	}
	return s
}

// Router registers handlers for http.ServeMux patterns.
type Router interface {
	Handle(pattern string, h http.Handler)
}

// StreamRouter is a Router that registers the Server-Sent Events streams apart from the other
// operations, for the my.surface label streaming (ADR-0055 §3): a stream is one request held
// open for its life. Register calls HandleStream for the streams when r is one, and Handle
// otherwise.
type StreamRouter interface {
	Router
	HandleStream(pattern string, h http.Handler)
}

// handleStream registers the stream h on r: by HandleStream when r is a StreamRouter.
func handleStream(r Router, pattern string, h http.Handler) {
	if sr, ok := r.(StreamRouter); ok {
		sr.HandleStream(pattern, h)
		return
	}
	r.Handle(pattern, h)
}

// Register registers every operation of the spec on r under BasePath, the generated ones and
// the hand-written streaming endpoints (streaming.go, voice_stream.go) and error reports (client_errors.go) and UX measurements (client_measurements.go) and the bundled OpenAPI document (openapi.go), behind authentication and rate limiting, with the security of each operation enforced (auth.go). Requests that
// match no operation are left to r, which answers them with its own 404 or 405 problem.
func (s *Server) Register(r Router) {
	strict := NewStrictHandlerWithOptions(s, []StrictMiddlewareFunc{s.rejectInvalidBodyText}, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  s.requestError,
		ResponseErrorHandlerFunc: s.responseError,
	})
	HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL:          BasePath,
		BaseRouter:       routerMux{r: r, wrap: s.wrapOperation},
		Middlewares:      []MiddlewareFunc{s.localize, trackBegin},
		ErrorHandlerFunc: s.requestError,
	})
	s.registerStreaming(r)
	s.registerTimelineStream(r)
	s.registerVoiceStream(r)
	s.registerClientErrors(r)
	s.registerClientMeasurements(r)
	s.registerOpenAPI(r)
}

// routerMux adapts a Router to the ServeMux that the generated code registers on, wrapping
// every operation's handler by its pattern.
type routerMux struct {
	r    Router
	wrap func(pattern string, h http.Handler) http.Handler
}

func (m routerMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.r.Handle(pattern, m.wrap(pattern, http.HandlerFunc(h)))
}

// ServeHTTP is never called: the Router serves the registered handlers.
func (routerMux) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNotFound)
}
