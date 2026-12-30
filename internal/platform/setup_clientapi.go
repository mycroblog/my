// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/instance"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/interface/authpages"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/interface/oauth"
	"github.com/mycroblog/my/internal/interface/web"
	"github.com/mycroblog/my/internal/platform/config"
)

// clientLimits returns the clientapi.Options.ClientLimit of the per-client caps of
// oauth_client_rate_limits (ADR-0090 §7): 5-minute windows like the per-account limit.
func clientLimits(read func(ctx context.Context) (map[string]int64, error), clock kernel.Clock, logger *slog.Logger) func(context.Context, string) (kernel.Limit, bool) {
	var (
		mu      sync.Mutex
		caps    map[string]int64
		expires time.Time
	)
	return func(ctx context.Context, clientID string) (kernel.Limit, bool) {
		now := clock.Now()
		mu.Lock()
		current, fresh := caps, now.Before(expires)
		mu.Unlock()
		if !fresh {
			// A failed read keeps the caps it has, and does not fail the request.
			next, err := read(ctx)
			if err != nil {
				logger.WarnContext(ctx, "reading the OAuth client rate limits failed", slog.Any("error", err))
				next = current
			}
			mu.Lock()
			caps, expires = next, now.Add(clientLimitsTTL)
			mu.Unlock()
			current = next
		}
		n, ok := current[clientID]
		return kernel.Limit{Name: "api.client", Max: n, Window: 5 * time.Minute}, ok
	}
}

// clientLimitsTTL is how long a process uses the caps it read: every authenticated request
// consults them, so a change of the setting takes up to this long to apply.
const clientLimitsTTL = time.Minute

// clientAPIRouter registers the client API's streams by HandleStream, on the streaming surface.
var _ clientapi.StreamRouter = clientAPIRouter{}

// setUpClientAPI registers the client API on every module, and makes the data of the webhook
// messages the admin API's representation (ADR-0060). It comes after every module it serves.
func (a *App) setUpClientAPI(cfg *config.Config, version string, accountLimit kernel.Limit) {
	if accountLimit.Max == 0 {
		accountLimit = clientapi.AccountLimit.WithMax(cfg.RateLimits.AccountRequests)
	}
	api := clientapi.New(clientapi.Options{
		Host: cfg.Host, Origin: cfg.ServerOrigin(), ResourceMetadataURL: cfg.ServerOrigin() + oauth.PathProtectedResourceMetadata, WebOrigin: cfg.WebOrigin, SoftwareVersion: version, SourceURL: config.VersionedSourceURL(cfg.SourceURL, version), StatusPageURL: cfg.StatusPageURL, Instance: a.Instance,
		// The health endpoint of the uptime monitors (ADR-0088 §15).
		ServerHealth: newHealthCache(a.readyCheck, a.Clock),
		// The counts and the operators of the landing page, read again every few minutes.
		Overview:      instance.NewOverview(overviewSources{a}, a.Clock),
		SendsEmail:    sendsEmail(cfg),
		Authenticator: a.Identity, Accounts: a.Accounts, Profiles: a.Accounts, Aliases: a.Accounts, Posting: a.Content, PostCounts: a.Content, Preferences: a.Identity, Badges: a.Identity, AutoDelete: a.AutoDelete, Drafts: a.Drafts, DraftSchedules: a.Drafts, TwoFactor: a.Identity, Passkeys: a.Identity, LinkedIdentities: a.Identity, AuthorizedApps: a.Identity, SignedInBrowsers: a.Identity, OAuthApps: a.Identity, Media: a.Media, UploadBudget: cfg.MediaUploadBudgetBytes,
		AccountDomain: cfg.AccountDomain, Graph: a.Graph, Subscriptions: a.Subscriptions, ThreadMutes: a.ThreadMutes, InstanceThumbnail: a.instanceThumbnail, MediaImage: a.mediaImage,
		Resolver: a.RemoteActors, StatusResolver: a.Resolver, RemoteProfiles: a.Accounts, VerifiedLinks: a.Accounts, AccountSearch: a.AccountSearch, AccountSuggestions: a.AccountSuggestions, TagSearch: a.TagSearch,
		Notifications: a.Notifications, NotificationPreferences: a.Notifications, NotificationPolicies: a.Notifications, Push: a.Push,
		Statuses: a.Content, Articles: a.Content, StatusReader: a.Statuses, Translations: a.Translation, Interactions: a.Interactions, InteractionRequests: a.Interactions, Threads: a.RemoteStatuses, Outboxes: a.RemoteStatuses,
		Timelines: a.Timeline, TimelineReader: a.Statuses, TimelineLanguages: a.timelineLanguages, Lists: a.Timeline, FollowedTags: a.Timeline, FeaturedTags: a.Timeline, KeywordFilters: a.Timeline, StatusFilters: a.Timeline, Conversations: a.Timeline,
		Streams: a.Streams, HomeEntries: a.Timeline, EntryLists: a.Timeline, DeletedAudience: a.Timeline, TimelineStreams: a.Streams, PublicEntries: a.Timeline,
		Permissions: a.Identity, InstanceHealth: a.InstanceHealth, DeliveryLog: a.DeliveryLog, DeadJobs: a.DeadJobs,
		Queue:      clientapi.QueueDashboard{Adapter: cfg.Queue, Inspector: a.JobInspector, Attempts: a.JobAttempts, Clock: a.Clock},
		Moderation: a.Moderation, UserAccounts: a.Accounts, FiledReports: a.Moderation, Severances: a.Moderation, Moves: a.Accounts,
		AccountModeration: a.Moderation, ProfileRestrictions: a.AccountPolicy, OwnModeration: a.Moderation,
		AccountAdmin: a.AccountAdmin, AccountReports: a.Moderation, PasswordResetLinks: a.Identity,
		AuditLog: a.Moderation,
		Rules:    a.Instance,
		// The rules of the link card crawler.
		LinkCardDomainRules: a.Instance,
		LinkCards:           a.LinkCards,
		DomainAllows:        a.Moderation,
		// The server-wide announcements (FR-726).
		Announcements: a.Instance,
		Roles:         a.Identity,
		Reports:       a.LocalReports,
		ReportCounts:  a.Moderation, RegistrationCounts: a.Identity, Registrations: a.Identity,
		OwnAppeals: a.Moderation, AppealModeration: a.Moderation, SignupBlocks: a.Moderation,
		DomainListSubscriptions: a.Moderation,
		OwnAccount:              a.Identity, VerificationEmails: a.Identity, Exports: a.Exports, Imports: a.Imports,
		Voice: a.voiceAPI(), StatusVoiceRooms: a.statusVoiceRoomsAPI(), Events: a.eventsAPI(), EventModeration: a.eventModerationAPI(), VoiceModeration: a.VoiceRooms, VoiceStreams: a.Streams,
		EventBoards:    eventBoards{a},
		FullTextSearch: a.searchAPI(),
		// The moves of local accounts check their targets as received Moves do (ADR-0089).
		LocalMoves: federation.NewLocalMoves(federation.LocalMovesDeps{
			Accounts: a.Accounts, Targets: a.RemoteActors, Aliases: a.Accounts,
			Domains: a.ModerationPolicy, Suspensions: a.ModerationPolicy, Limits: a.ModerationPolicy,
		}),
		MoveConfirmations: a.Identity,
		// The instance texts and the web client's pages of the documents among them (#489), which
		// GET /instance/documents/{kind} feeds.
		InstanceTexts: a.Instance, Documents: a.Instance, TermsPath: web.PathAboutTerms, PrivacyPolicyPath: web.PathAboutPrivacyPolicy,
		// The instance settings, and the invites with the registration page they open (#624).
		Settings: a.Instance, SignInLimit: a.Identity, SingleUserAccount: a.Identity, Invites: a.Identity, OwnInvites: a.Identity, OAuthClients: a.Identity, LoginProviders: a.Identity, SignUpPath: authpages.PathSignUp,
		// The instance theme (ADR-0059) and the URLs of its stylesheets, which the web handler serves.
		Themes: a.Instance, BrandImages: a.Instance, Closures: a.Instance, ClosureEvents: a.Instance, ThemeStylesheetPath: web.ThemeStylesheetPath,
		// The custom emoji of the picker and their administration (ADR-0051).
		CustomEmojis:        a.CustomEmojis,
		CustomEmojiMaxBytes: a.CustomEmojis.MaxBytes(),
		CustomEmojiRequests: a.CustomEmojis,
		// The instance's webhooks (ADR-0060).
		Webhooks:     a.Webhooks,
		WebhookReads: webhookReads{a},
		// The decisions of the decision hooks (ADR-0147 §9).
		HookDecisions: a.Hooks,
		HookAppeals:   a.Hooks,
		// A drop can be run again while the inbox keeps the document it received.
		DroppedActivities: a.Inbox,
		// The error groups (ADR-0103 §8).
		ErrorGroups: a.Diagnostics,
		// The UX measurements of the web client (ADR-0167 §3).
		UXMeasurements: a.UXMeasurements,
		// The relays the instance joins (ADR-0006).
		Relays: a.Relays,
		// The refetch of remote posts from their servers (FR-407).
		Refetches: a.Refetches,
		// The billing imports (ADR-0068).
		BillingImports: a.Finance,
		// The instance's costs (ADR-0067).
		Costs: a.Finance, Income: a.Finance, FundingMeters: a.Finance,
		// The exchange rates (ADR-0067 §24).
		ExchangeRates: a.Finance,
		// The supporter program (ADR-0072) and the page of its commerce disclosures (§13).
		Supporters: a.Supporters, OwnSupporters: a.Supporters, CommerceDisclosurePath: web.PathAboutCommerceDisclosure,
		// The tips (ADR-0162).
		Tips: a.Supporters,
		// The payment provider's state and the reconciliation by hand (ADR-0074 §4).
		Payments: a.paymentsAPI(),
		// The answers to the requests with an Idempotency-Key (ADR-0028 §18), which the KV cleanup purges.
		Idempotency: a.KV, IdempotencySecret: a.Instance.IdempotencyKey,
		AnonymousLimit:    clientapi.AnonymousLimit.WithMax(cfg.RateLimits.AnonymousRequests),
		PostLimit:         clientapi.PostLimit.WithMax(cfg.RateLimits.Posts),
		UploadLimit:       clientapi.UploadLimit.WithMax(cfg.RateLimits.MediaUploads),
		StatusSearchLimit: clientapi.StatusSearchLimit.WithMax(cfg.RateLimits.PostSearches),
		ResolveLimit:      clientapi.ResolveLimit.WithMax(cfg.RateLimits.RemoteLookups),
		ReportLimit:       clientapi.ReportLimit.WithMax(cfg.RateLimits.Reports),
		RateLimiter:       a.RateLimiter, AccountLimit: accountLimit, ClientLimit: clientLimits(func(ctx context.Context) (map[string]int64, error) {
			s, err := a.Instance.Settings(ctx)
			return s.OAuthClientRateLimits(), err
		}, a.Clock, a.Logger),
		Locales: a.Locales, RequestID: RequestID, Logger: a.Logger, Meter: a.Meter, Tracer: a.Tracer,
		ErrorReporter: a.ErrorReporter,
	})
	api.Register(clientAPIRouter{a})
	// The data of the webhook messages is the admin API's representation (ADR-0060).
	a.Webhooks.SetPresenter(api)
}

// timelineLanguages returns the languages that a user's timelines show (FR-208); a user without
// preferences sees every language.
func (a *App) timelineLanguages(ctx context.Context, userID string) ([]string, error) {
	p, err := a.Identity.Preferences(ctx, userID)
	if errors.Is(err, identity.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return p.TimelineLanguages, nil
}
