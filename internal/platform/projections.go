// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"context"

	"github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/diagnostics"
	"github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/gathering"
	"github.com/mycroblog/my/internal/app/graph"
	apphook "github.com/mycroblog/my/internal/app/hook"
	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/instance"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/notification"
	"github.com/mycroblog/my/internal/app/projection"
	"github.com/mycroblog/my/internal/app/supporters"
	"github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/app/voice"
	"github.com/mycroblog/my/internal/app/webhook"
	"github.com/mycroblog/my/internal/platform/config"
)

// projectionRepositories are the repositories whose modules' rebuild functions the projections
// run.
type projectionRepositories struct {
	accounts      account.Repository
	instances     instance.Repository
	follows       graph.Repository
	statuses      content.Repository
	interactions  content.InteractionRepository
	emojis        content.CustomEmojiRepository
	quotes        content.QuoteRepository
	feeds         timeline.Repository
	notifications notification.Repository
	moderation    moderation.Repository
	decisions     apphook.Repository
	identities    identity.Repository
	webhooks      webhook.Repository
	relays        federation.RelayRepository
	finance       finance.Repository
	supporters    supporters.Repository
	voice         voice.Repository
	gatherings    gathering.Repository
	diagnostics   diagnostics.Repository
	drafts        content.DraftRepository
}

// projectionRepositories returns the repositories of the database that the projections rebuild.
func (r *repositories) projectionRepositories() projectionRepositories {
	return projectionRepositories{
		accounts: r.accounts, instances: r.instances, follows: r.follows, statuses: r.statuses, interactions: r.interactions, emojis: r.emojis,
		feeds: r.feeds, notifications: r.notifs, moderation: r.mods, decisions: r.decisions, identities: r.identities, webhooks: r.hooks, relays: r.feds,
		finance: r.finance, quotes: r.quotes, supporters: r.supporters, voice: r.voice, gatherings: r.gatherings,
		diagnostics: r.diagnostics, drafts: r.drafts,
	}
}

// ProjectionDrifts is the my.projection.drifts metric: the verifications of projection.verify that
// found a projection drifted from its sources, by projection, which the job reports and leaves.
var ProjectionDrifts = kernel.Instrument{
	Name: "my.projection.drifts", Unit: "{verification}", Description: "Verifications of the scheduled projection.verify that found a projection drifted from its sources, by projection.",
	LabelKeys: []string{labelProjection},
}

const labelProjection = "my.projection"

// setUpProjections builds the service of `my projection` and registers the projection.verify
// job, which runs on a schedule only with projection_verify_interval. Each projection runs its module's rebuild function; the order is
// the order of `my projection list` and of the job.
func (a *App) setUpProjections(cfg *config.Config, store projection.Store, r projectionRepositories) {
	drifts := kernel.MeterOrNop(a.Meter).Counter(ProjectionDrifts)
	a.Projections = projection.NewService(projection.Options{
		UnitOfWork: a.UnitOfWork, Store: store, Logger: a.Logger, Jobs: a.Jobs,
		// The worker verifies them on a schedule only when the operator asks for one (#3534).
		VerifyInterval: cfg.ProjectionVerifyInterval,
		OnDrift: func(ctx context.Context, name string) {
			drifts.Add(ctx, 1, kernel.NewLabels(labelProjection, name))
		},
		Projections: []projection.Projection{
			{
				Name: "instance", Module: "instance",
				Tables: []string{"instance_settings", "instance_texts", "instance_rule_heads", "instance_theme", "instance_theme_draft", "instance_brands", "announcement_heads", "service_closure_heads"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return instance.RebuildProjections(ctx, u, r.instances)
				},
			},
			{
				Name: "account", Module: "account",
				Tables: []string{"account_handles", "account_profile_heads", "account_lifecycle_states", "remote_account_heads", "account_move_states"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return account.RebuildProjections(ctx, u, r.accounts)
				},
			},
			{
				Name: "identity", Module: "identity",
				Tables: []string{
					"user_roles", "user_registration_states", "user_primary_emails", "email_suppressions", "login_provider_heads",
					"user_external_identities",
				},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return identity.RebuildProjections(ctx, u, r.identities)
				},
			},
			{
				Name: "moderation", Module: "moderation",
				Tables: []string{"account_restrictions", "domain_restrictions", "report_states", "appeal_states"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return moderation.RebuildProjections(ctx, u, r.moderation, a.Clock)
				},
			},
			{
				// After moderation: the terms leave out the accounts that it suspends.
				Name: "account_search_terms", Module: "account",
				Tables: []string{"account_search_terms"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return a.SearchTerms.Rebuild(ctx, u)
				},
			},
			{
				Name: "graph", Module: "graph",
				Tables: []string{"follow_edges", "follow_counters", "block_edges"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return graph.RebuildProjections(ctx, u, r.follows)
				},
			},
			{
				Name: "content", Module: "content",
				Tables: []string{"status_heads", "status_mention_index", "status_reply_links", "status_counters", "account_post_counters", "local_post_counters", "poll_tallies"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return content.RebuildProjections(ctx, u, r.statuses)
				},
			},
			{
				Name: "scheduled_drafts", Module: "content",
				Tables: []string{"scheduled_drafts"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return content.RebuildScheduledDrafts(ctx, u, r.drafts)
				},
			},
			{
				Name: "status_sensitivity_overrides", Module: "content",
				Tables: []string{"status_sensitivity_overrides"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return content.RebuildSensitivityOverrides(ctx, u, r.statuses,
						func(ctx context.Context, tx uow.Tx, mark func(string, content.SensitivitySource) error) error {
							err := moderation.ReplaySensitivityMarks(ctx, tx, r.moderation, func(statusID, actionID string) error {
								return mark(statusID, content.SensitivitySource{ActionID: actionID})
							})
							if err != nil {
								return err
							}
							return apphook.ReplaySensitivityMarks(ctx, tx, r.decisions, func(statusID, decisionID string) error {
								return mark(statusID, content.SensitivitySource{HookDecisionID: decisionID})
							})
						})
				},
			},
			{
				// a.LinkCards is built after the projections, before any rebuild runs.
				Name: "status_link_cards", Module: "content",
				Tables: []string{"status_link_cards"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return a.LinkCards.RebuildStatusLinkCards(ctx, u)
				},
			},
			{
				Name: "boost_edges", Module: "content",
				Tables: []string{"boost_edges", "status_reaction_counts"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return content.RebuildInteractionProjections(ctx, u, r.interactions)
				},
			},
			{
				Name: "custom_emoji_pending_requests", Module: "content",
				Tables: []string{"custom_emoji_pending_requests"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return content.RebuildCustomEmojiRequestProjection(ctx, u, r.emojis)
				},
			},
			{
				Name: "interaction_request_states", Module: "content",
				Tables: []string{"interaction_request_states"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return content.RebuildInteractionStates(ctx, u, r.quotes)
				},
			},
			{
				Name: "feeds", Module: "timeline",
				Tables: []string{
					"feed_entries", "feed_direct_recipients", "feed_tag_entries", "tag_usage", "feed_follow_edges", "feed_exclusions", "feed_domain_mutes",
					"feed_conversation_participants", "feed_conversations",
					// Not a projection, but the rebuild takes out the members whose follow the
					// rebuilt feed_follow_edges lacks: shadowed like the others, so that the
					// verification writes no table of the database, and the rebuild writes those
					// deletions as it writes the rest of the difference.
					"list_members",
				},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return timeline.RebuildProjections(ctx, u, r.feeds, localHosts(cfg),
						timeline.ContentSource(r.statuses, r.interactions), timeline.GraphSource(r.follows))
				},
			},
			{
				Name: "feed_restrictions", Module: "timeline",
				Tables: []string{"feed_author_restrictions", "feed_domain_restrictions"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return timeline.RebuildRestrictions(ctx, u, r.feeds, a.Accounts, moderatedEffects{a}, a.Clock,
						timeline.ModerationSource(r.moderation, a.Clock), timeline.AccountSource(r.accounts))
				},
			},
			{
				Name: "notification_exclusions", Module: "notification",
				Tables: []string{"notification_exclusions", "notification_domain_exclusions"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return notification.RebuildExclusions(ctx, u, r.notifications, notification.GraphSource(r.follows))
				},
			},
			{
				Name: "notification_requests", Module: "notification",
				Tables: []string{"notification_requests"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return notification.RebuildRequests(ctx, u, r.notifications)
				},
			},
			{
				Name: "notification_deleted_statuses", Module: "notification",
				Tables: []string{"notification_deleted_statuses"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return notification.RebuildDeletedStatuses(ctx, u, r.notifications, a.Content)
				},
			},
			{
				Name: "relay_states", Module: "federation",
				Tables: []string{"relay_states"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return federation.RebuildRelayStates(ctx, u, r.relays)
				},
			},
			{
				Name: "webhook", Module: "webhook",
				Tables: []string{"webhook_endpoint_heads", "webhook_endpoint_failures"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return webhook.RebuildProjections(ctx, u, r.webhooks)
				},
			},
			{
				Name: "finance", Module: "finance",
				Tables: []string{"cost_item_heads", "imported_cost_heads"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return finance.RebuildProjections(ctx, u, r.finance)
				},
			},
			{
				Name: "supporters", Module: "supporters",
				Tables: []string{
					"supporter_plan_heads", "supporter_plan_price_heads", "supporter_subscription_heads",
					"supporter_live_subscriptions", "supporter_subscription_deadlines", "supporter_open_tips",
				},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return supporters.RebuildProjections(ctx, u, r.supporters)
				},
			},
			{
				Name: "voice", Module: "voice",
				Tables: []string{"voice_room_heads", "voice_room_participants"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return voice.RebuildProjections(ctx, u, r.voice)
				},
			},
			{
				Name: "gathering", Module: "gathering",
				Tables: []string{"gathering_attendees", "gathering_heads", "gathering_coorganizers", "gathering_dues"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					if err := gathering.RebuildProjections(ctx, u, r.gatherings); err != nil {
						return err
					}
					// The due times read the heads and the attendees derived above.
					return gathering.RebuildDues(ctx, u, r.gatherings, a.Clock.Now())
				},
			},
			{
				Name: "diagnostics", Module: "diagnostics",
				Tables: []string{"error_group_states"},
				Rebuild: func(ctx context.Context, u uow.UnitOfWork) error {
					return diagnostics.RebuildProjections(ctx, u, r.diagnostics)
				},
			},
		},
	})
	a.Projections.RegisterJobs(a.Handlers, a.Scheduler)
}
