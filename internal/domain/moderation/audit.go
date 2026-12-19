// SPDX-License-Identifier: AGPL-3.0-only

package moderation

import (
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
)

// The audit log (FR-704, ADR-0058): one append-only entry per operation of a moderator or an
// administrator, written in the transaction of the operation. An entry names who did what to
// which target and copies the target's display name, so that it stays readable after the
// target is erased; reasons and notes stay in the source event.

// AuditActorKind is who performed an audited operation (audit_log_entries.actor_kind).
type AuditActorKind string

// Kinds of actors.
const (
	// AuditActorUser is a moderator or an administrator signed in; the entry names the user.
	AuditActorUser AuditActorKind = "user"
	// AuditActorCLI is the command line, which acts as no user.
	AuditActorCLI AuditActorKind = "cli"
	// AuditActorSystem is the server itself, such as a scheduled job.
	AuditActorSystem AuditActorKind = "system"
	// AuditActorRemote is another server.
	AuditActorRemote AuditActorKind = "remote"
)

// Valid reports whether k is one of the kinds of actors.
func (k AuditActorKind) Valid() bool {
	switch k {
	case AuditActorUser, AuditActorCLI, AuditActorSystem, AuditActorRemote:
		return true
	}
	return false
}

// AuditTargetKind is the kind of what an audited operation acted on
// (audit_log_entries.target_kind).
type AuditTargetKind string

// Kinds of targets.
const (
	AuditTargetAccount     AuditTargetKind = "account"
	AuditTargetStatus      AuditTargetKind = "status"
	AuditTargetDomain      AuditTargetKind = "domain"
	AuditTargetReport      AuditTargetKind = "report"
	AuditTargetAppeal      AuditTargetKind = "appeal"
	AuditTargetUser        AuditTargetKind = "user"
	AuditTargetRole        AuditTargetKind = "role"
	AuditTargetSetting     AuditTargetKind = "setting"
	AuditTargetRule        AuditTargetKind = "rule"
	AuditTargetSignupBlock AuditTargetKind = "signup_block"
	// AuditTargetHookDecision is a decision of a decision hook (ADR-0147 §11); its label is the
	// hook and the key of the subject.
	AuditTargetHookDecision AuditTargetKind = "hook_decision"
	// AuditTargetCustomEmoji is a custom emoji (ADR-0051 §5); its label is :shortcode:, or
	// :shortcode:@domain for a remote one.
	AuditTargetCustomEmoji AuditTargetKind = "custom_emoji"
	// AuditTargetWebhook is a webhook endpoint (ADR-0060); its label is its description and the
	// host name of its URL, never the URL, which may hold a secret.
	AuditTargetWebhook AuditTargetKind = "webhook"
	// AuditTargetAnnouncement is a server-wide announcement (FR-726); its label is the first
	// line of its body.
	AuditTargetAnnouncement AuditTargetKind = "announcement"
	// AuditTargetInvite is an invite (ADR-0058); its label is the first characters of its code,
	// never the whole code, which lets anyone sign up while the invite works.
	AuditTargetInvite AuditTargetKind = "invite"
	// AuditTargetRelay is a relay (ADR-0006); its label is its registered URL.
	AuditTargetRelay AuditTargetKind = "relay"
	// AuditTargetBillingSource is a source of the billing imports (ADR-0068); its ID is the
	// source's name (aws, gcp) and its label the provider's name.
	AuditTargetBillingSource AuditTargetKind = "billing_source"
	// AuditTargetCostItem is a cost item of the instance (ADR-0067 §7); its label is the item's
	// name.
	AuditTargetCostItem AuditTargetKind = "cost_item"
	// AuditTargetSupporterProgram is the supporter program (ADR-0072 §16); its ID is the program
	// change and its label the payment provider's name.
	AuditTargetSupporterProgram AuditTargetKind = "supporter_program"
	// AuditTargetSupporterPlan is a supporter plan; its label is the plan's name.
	AuditTargetSupporterPlan AuditTargetKind = "supporter_plan"
	// AuditTargetSupporterSubscription is a subscription to a supporter plan; its label is the
	// plan's name and the subscriber's handle.
	AuditTargetSupporterSubscription AuditTargetKind = "supporter_subscription"
	// AuditTargetCustomEmojiRequest is a request of a holder of create_custom_emojis (ADR-0070
	// §8); its label is the :shortcode: of the requested emoji.
	AuditTargetCustomEmojiRequest AuditTargetKind = "custom_emoji_request"
	// AuditTargetPaymentProvider is the payment provider of the supporter program (ADR-0074);
	// its ID and its label are the provider's name (stripe, payjp).
	AuditTargetPaymentProvider AuditTargetKind = "payment_provider"
	// AuditTargetOAuthClient is an OAuth client (ADR-0090 §1); its ID is oauth_clients.id and
	// its label the client's name and client_id.
	AuditTargetOAuthClient AuditTargetKind = "oauth_client"
	// AuditTargetOAuthClientHost is a host whose Client ID Metadata Documents an administrator
	// denied (ADR-0090 §1); its ID and its label are the host.
	AuditTargetOAuthClientHost AuditTargetKind = "oauth_client_host"
	// AuditTargetInstance is the instance itself, for its service closure (ADR-0088 §1); its ID
	// and its label are "service_closure".
	AuditTargetInstance AuditTargetKind = "instance"
	// AuditTargetVoiceRoom is a voice chat room (ADR-0100 §11); its ID is voice_rooms.id and its
	// label is the room's name when the operation happened.
	AuditTargetVoiceRoom AuditTargetKind = "voice_room"
	// AuditTargetLoginProvider is an external login provider (ADR-0106 §2); its ID is
	// login_providers.id and its label the provider's display name.
	AuditTargetLoginProvider AuditTargetKind = "login_provider"
	// AuditTargetLinkCardDomain is the domain of a rule of the link card crawler; its ID and its
	// label are the canonical domain.
	AuditTargetLinkCardDomain AuditTargetKind = "link_card_domain"
	// AuditTargetLinkCard is the link card of a URL that posts link; its ID and its label are the
	// normalized URL.
	AuditTargetLinkCard AuditTargetKind = "link_card"
	// AuditTargetDomainAllow is a domain of the allowlist of federation (ADR-0159 §8); its ID and
	// its label are the canonical domain.
	AuditTargetDomainAllow AuditTargetKind = "domain_allow"
	// AuditTargetDomainListSubscription is a subscription to a domain block list (ADR-0159 §8);
	// its ID is domain_list_subscriptions.id and its label the subscription's title.
	AuditTargetDomainListSubscription AuditTargetKind = "domain_list_subscription"
	// AuditTargetEvent is an event of the local users (ADR-0161 §14); its ID and its label are
	// gatherings.id: the title goes with the erasure of the account that wrote it, and the
	// moderators read it from the report.
	AuditTargetEvent AuditTargetKind = "event"
	// AuditTargetExchangeRate is an exchange rate of the finance module (ADR-0067 §24); its ID is
	// the rate's and its label the pair, such as USD:JPY.
	AuditTargetExchangeRate AuditTargetKind = "exchange_rate"
)

var auditTargetKinds = []AuditTargetKind{
	AuditTargetAccount, AuditTargetStatus, AuditTargetDomain, AuditTargetReport, AuditTargetAppeal,
	AuditTargetUser, AuditTargetRole, AuditTargetSetting, AuditTargetRule, AuditTargetSignupBlock,
	AuditTargetCustomEmoji, AuditTargetWebhook, AuditTargetAnnouncement, AuditTargetInvite, AuditTargetRelay,
	AuditTargetBillingSource, AuditTargetCostItem, AuditTargetSupporterProgram, AuditTargetSupporterPlan,
	AuditTargetSupporterSubscription, AuditTargetCustomEmojiRequest, AuditTargetPaymentProvider,
	AuditTargetOAuthClient, AuditTargetOAuthClientHost, AuditTargetInstance, AuditTargetVoiceRoom,
	AuditTargetLoginProvider, AuditTargetLinkCardDomain, AuditTargetLinkCard, AuditTargetHookDecision,
	AuditTargetDomainAllow,
	AuditTargetDomainListSubscription,
	AuditTargetEvent,
	AuditTargetExchangeRate,
}

// AuditTargetKinds returns every kind of target, in the order of the schema's CHECK.
func AuditTargetKinds() []AuditTargetKind { return slices.Clone(auditTargetKinds) }

// Valid reports whether k is one of the kinds of targets.
func (k AuditTargetKind) Valid() bool { return slices.Contains(auditTargetKinds, k) }

// AuditAction is the kind of an audited operation (audit_log_entries.action). Each action has
// one kind of target (AuditAction.Target).
type AuditAction string

// Audited operations. A new administrative operation adds its action here, to the schema's
// CHECK, and to the API's enum, and emits it from its use case.
const (
	// AuditAccountActionIssued: an action on an account (moderation_actions).
	AuditAccountActionIssued AuditAction = "account_action_issued"
	// AuditAccountActionLifted: the lift of an action on an account (moderation_action_lifts).
	AuditAccountActionLifted AuditAction = "account_action_lifted"
	// AuditDomainActionIssued: an action on a domain (domain_moderation_actions).
	AuditDomainActionIssued AuditAction = "domain_action_issued"
	// AuditDomainActionLifted: the lift of an action on a domain.
	AuditDomainActionLifted AuditAction = "domain_action_lifted"
	// AuditReportAssigned: a moderator took a report, or was given it (report_assignments).
	AuditReportAssigned AuditAction = "report_assigned"
	// AuditReportUnassigned: a report was left to nobody (report_assignments).
	AuditReportUnassigned AuditAction = "report_unassigned"
	// AuditReportResolved: a report was resolved (report_resolutions).
	AuditReportResolved AuditAction = "report_resolved"
	// AuditReportReopened: a resolved report was reopened (report_reopenings).
	AuditReportReopened AuditAction = "report_reopened"
	// AuditReportNoteAdded: a moderator wrote an internal note on a report (report_notes).
	AuditReportNoteAdded AuditAction = "report_note_added"
	// AuditReportForwarded: a report was forwarded to the target's server after it was filed
	// (report_forwards).
	AuditReportForwarded AuditAction = "report_forwarded"
	// AuditRegistrationApproved: a pending registration was approved (registration_decisions).
	AuditRegistrationApproved AuditAction = "registration_approved"
	// AuditRegistrationRejected: a pending registration was rejected (registration_decisions).
	AuditRegistrationRejected AuditAction = "registration_rejected"
	// AuditSettingChanged: an instance setting got a new value (instance_setting_revisions).
	AuditSettingChanged AuditAction = "setting_changed"
	// AuditTextChanged: an instance text got a new text (instance_text_revisions).
	AuditTextChanged AuditAction = "text_changed"
	// AuditRuleAdded: a new instance rule (instance_rule_revisions).
	AuditRuleAdded AuditAction = "rule_added"
	// AuditRuleRevised: new texts of a rule (instance_rule_revisions).
	AuditRuleRevised AuditAction = "rule_revised"
	// AuditRuleMoved: a rule moved among the rules in effect (instance_rule_revisions).
	AuditRuleMoved AuditAction = "rule_moved"
	// AuditRuleRetired: a rule was retired (instance_rule_retirements).
	AuditRuleRetired AuditAction = "rule_retired"
	// AuditRoleGranted: a role was granted to a user (user_role_grants).
	AuditRoleGranted AuditAction = "role_granted"
	// AuditRoleRevoked: a role was revoked from a user (user_role_revocations).
	AuditRoleRevoked AuditAction = "role_revoked"
	// AuditRoleCreated: a new role (roles, role_permissions); the operation has no row of its own.
	AuditRoleCreated AuditAction = "role_created"
	// AuditRoleUpdated: the position or the permissions of a role changed (roles,
	// role_permissions); the operation has no row of its own.
	AuditRoleUpdated AuditAction = "role_updated"
	// AuditRoleDeleted: a role that nobody held was deleted; the operation has no row of its own.
	AuditRoleDeleted AuditAction = "role_deleted"
	// AuditAppealUpheld: an appeal was decided and its action kept (moderation_appeal_decisions).
	AuditAppealUpheld AuditAction = "appeal_upheld"
	// AuditAppealOverturned: an appeal was decided and its action lifted
	// (moderation_appeal_decisions); the lift has its own account_action_lifted entry.
	AuditAppealOverturned AuditAction = "appeal_overturned"
	// AuditAccountDeletionCanceled: an overturned appeal of a ban canceled the scheduled
	// deletion of the account (account_lifecycle_events, deletion_canceled).
	AuditAccountDeletionCanceled AuditAction = "account_deletion_canceled"
	// AuditRevealedPrivateData: a moderator was shown the email address and the IP addresses of
	// a local account (FR-714); the operation has no row of its own.
	AuditRevealedPrivateData AuditAction = "revealed_private_data"
	// AuditSignupBlockAdded: a new sign-up block (signup_blocks).
	AuditSignupBlockAdded AuditAction = "signup_block_added"
	// AuditHookDecisionApplied: the server acted on a decision hook's verdict and left state
	// (mark_sensitive, a filed flag, require_approval); drop and reject stay in hook_decisions.
	AuditHookDecisionApplied AuditAction = "hook_decision_applied"
	// AuditHookDecisionOverridden: a moderator cancelled a decision (hook_decision_overrides).
	AuditHookDecisionOverridden AuditAction = "hook_decision_overridden"
	// AuditHookAppealUpheld: a moderator upheld the appeal of a reject of local.status, and the
	// decision stays (hook_decision_appeal_decisions); its target is the decision.
	AuditHookAppealUpheld AuditAction = "hook_appeal_upheld"
	// AuditSignupBlockLifted: a sign-up block was lifted (signup_block_lifts).
	AuditSignupBlockLifted AuditAction = "signup_block_lifted"
	// AuditTwoFactorDisabled: an administrator removed the two-factor authentication of a local
	// account (totp_enrollment_revocations).
	AuditTwoFactorDisabled AuditAction = "two_factor_disabled"
	// AuditPasswordResetLinkIssued: an administrator issued a password reset link for the user
	// of a local account (user_tokens, purpose password_reset).
	AuditPasswordResetLinkIssued AuditAction = "password_reset_link_issued"
	// AuditEmailSuppressionLifted: a moderator lifted the suppression of the primary email
	// address of a local account (email_suppression_lifts, reason moderator).
	AuditEmailSuppressionLifted AuditAction = "email_suppression_lifted"
	// AuditAccountMoved: a local account that moderation limits moved to another local account,
	// which does not inherit the limit (account_moves, ADR-0089); the user who moved is the
	// actor, and the entry tells the moderators to decide on the target.
	AuditAccountMoved AuditAction = "account_moved"
	// AuditCustomEmojiCreated: a local custom emoji was registered (custom_emojis).
	AuditCustomEmojiCreated AuditAction = "custom_emoji_created"
	// AuditCustomEmojiImageReplaced: a local custom emoji got a new image (custom_emoji_images).
	AuditCustomEmojiImageReplaced AuditAction = "custom_emoji_image_replaced"
	// AuditCustomEmojiCopied: a remote custom emoji was copied into a new local one
	// (custom_emojis).
	AuditCustomEmojiCopied AuditAction = "custom_emoji_copied"
	// AuditCustomEmojiUpdated: the category, aliases, or place in the picker of a local custom
	// emoji changed (custom_emoji_settings, custom_emoji_aliases).
	AuditCustomEmojiUpdated AuditAction = "custom_emoji_updated"
	// AuditCustomEmojiEnabled and AuditCustomEmojiDisabled: a custom emoji, local or remote, was
	// enabled or disabled (custom_emoji_settings).
	AuditCustomEmojiEnabled  AuditAction = "custom_emoji_enabled"
	AuditCustomEmojiDisabled AuditAction = "custom_emoji_disabled"
	// AuditCustomEmojiDeleted: a local custom emoji was deleted with its images; the operation
	// has no row of its own.
	AuditCustomEmojiDeleted AuditAction = "custom_emoji_deleted"
	// AuditWebhookCreated: a webhook endpoint was set up (webhook_endpoints).
	AuditWebhookCreated AuditAction = "webhook_created"
	// AuditWebhookUpdated: the URL, description, or events of a webhook endpoint changed
	// (webhook_endpoint_revisions).
	AuditWebhookUpdated AuditAction = "webhook_updated"
	// AuditWebhookDeleted, AuditWebhookEnabled, and AuditWebhookDisabled: a webhook endpoint
	// changed state (webhook_endpoint_state_changes); the server disables one that answers 410
	// Gone or keeps failing, as the system actor.
	AuditWebhookDeleted  AuditAction = "webhook_deleted"
	AuditWebhookEnabled  AuditAction = "webhook_enabled"
	AuditWebhookDisabled AuditAction = "webhook_disabled"
	// AuditWebhookSecretRotated: a webhook endpoint got a new secret (webhook_secrets).
	AuditWebhookSecretRotated AuditAction = "webhook_secret_rotated"
	// AuditAnnouncementCreated: a new announcement, as a draft or published at once
	// (announcements).
	AuditAnnouncementCreated AuditAction = "announcement_created"
	// AuditAnnouncementUpdated: the body or the window of an announcement changed
	// (announcement_revisions).
	AuditAnnouncementUpdated AuditAction = "announcement_updated"
	// AuditAnnouncementPublished and AuditAnnouncementWithdrawn: an announcement was published or
	// withdrawn; AuditAnnouncementDeleted: a draft was deleted (announcement_state_changes).
	AuditAnnouncementPublished AuditAction = "announcement_published"
	AuditAnnouncementWithdrawn AuditAction = "announcement_withdrawn"
	AuditAnnouncementDeleted   AuditAction = "announcement_deleted"
	// AuditInviteCreated: an invite was created (invites).
	AuditInviteCreated AuditAction = "invite_created"
	// AuditInviteRevoked: an invite was revoked (invite_revocations).
	AuditInviteRevoked AuditAction = "invite_revoked"
	// AuditRelayAdded: a relay was registered (relays).
	AuditRelayAdded AuditAction = "relay_added"
	// AuditRelayFollowed and AuditRelayUnfollowed: the instance actor sent the Follow that joins
	// a relay or the Undo that leaves it (relay_events, follow_sent and left).
	AuditRelayFollowed   AuditAction = "relay_followed"
	AuditRelayUnfollowed AuditAction = "relay_unfollowed"
	// AuditRelayRemoved: the registration of a relay was deleted with its events; the operation
	// has no row of its own.
	AuditRelayRemoved AuditAction = "relay_removed"
	// AuditRelayAccepted and AuditRelayRejected: a relay accepted or rejected the Follow
	// (relay_events, accepted and rejected), as the remote actor.
	AuditRelayAccepted AuditAction = "relay_accepted"
	AuditRelayRejected AuditAction = "relay_rejected"
	// AuditStatusRefetchQueued: the refetch of a remote post from its origin was queued
	// (FR-407); the operation has no row of its own.
	AuditStatusRefetchQueued AuditAction = "status_refetch_queued"
	// AuditAccountStatusesRefetchQueued: the refetch of the posts of a remote account was
	// queued; the operation has no row of its own.
	AuditAccountStatusesRefetchQueued AuditAction = "account_statuses_refetch_queued"
	// AuditDomainStatusesRefetchQueued: the refetch of the posts of the accounts of a remote
	// domain was queued; the operation has no row of its own.
	AuditDomainStatusesRefetchQueued AuditAction = "domain_statuses_refetch_queued"
	// AuditBillingImportQueued: an administrator queued an import of a billing source now
	// (ADR-0068 §2); the operation has no row of its own.
	AuditBillingImportQueued AuditAction = "billing_import_queued"
	// AuditCostItemCreated, AuditCostItemRelabeled, AuditCostItemPriceRevised,
	// AuditCostItemEndChanged, AuditCostItemDeleted: an administrator recorded a cost item,
	// changed its name, provider, category, or memo, revised its price, changed its end, or
	// deleted it (ADR-0067 §7).
	AuditCostItemCreated      AuditAction = "cost_item_created"
	AuditCostItemRelabeled    AuditAction = "cost_item_relabeled"
	AuditCostItemPriceRevised AuditAction = "cost_item_price_revised"
	AuditCostItemEndChanged   AuditAction = "cost_item_end_changed"
	AuditCostItemDeleted      AuditAction = "cost_item_deleted"
	// AuditSupporterProgramEnabled, AuditSupporterProgramDisabled: an administrator enabled or
	// disabled the supporter program (supporter_program_changes, ADR-0072 §2).
	AuditSupporterProgramEnabled  AuditAction = "supporter_program_enabled"
	AuditSupporterProgramDisabled AuditAction = "supporter_program_disabled"
	// AuditSupporterTipsEnabled, AuditSupporterTipsRevised, AuditSupporterTipsDisabled: an
	// administrator enabled the tips, changed their amounts, or disabled them
	// (supporter_tip_changes, ADR-0162 §17). The target is the supporter program.
	AuditSupporterTipsEnabled  AuditAction = "supporter_tips_enabled"
	AuditSupporterTipsRevised  AuditAction = "supporter_tips_revised"
	AuditSupporterTipsDisabled AuditAction = "supporter_tips_disabled"
	// AuditSupporterPlanCreated, AuditSupporterPlanRevised, AuditSupporterPlanRetired: an
	// administrator created a supporter plan, changed its terms, or retired it (supporter_plans,
	// supporter_plan_revisions, supporter_plan_retirements).
	AuditSupporterPlanCreated AuditAction = "supporter_plan_created"
	AuditSupporterPlanRevised AuditAction = "supporter_plan_revised"
	AuditSupporterPlanRetired AuditAction = "supporter_plan_retired"
	// AuditSupporterSubscriptionEnded: an administrator ended a subscription at once,
	// without a refund (supporter_subscription_transitions, ADR-0072 §10).
	AuditSupporterSubscriptionEnded AuditAction = "supporter_subscription_ended"
	// AuditCustomEmojiRequestSubmitted, AuditCustomEmojiRequestWithdrawn,
	// AuditCustomEmojiRequestApproved, and AuditCustomEmojiRequestRejected: a holder of
	// create_custom_emojis requested a custom emoji or a new image of one
	// (custom_emoji_requests), withdrew the request, or a holder of manage_custom_emojis approved
	// or rejected it (custom_emoji_request_outcomes, ADR-0070 §8). An approval also records the
	// custom_emoji_created or custom_emoji_image_replaced of the emoji.
	AuditCustomEmojiRequestSubmitted AuditAction = "custom_emoji_request_submitted"
	AuditCustomEmojiRequestWithdrawn AuditAction = "custom_emoji_request_withdrawn"
	AuditCustomEmojiRequestApproved  AuditAction = "custom_emoji_request_approved"
	AuditCustomEmojiRequestRejected  AuditAction = "custom_emoji_request_rejected"
	// AuditPaymentReconcileQueued: an administrator queued a reconciliation with the payment
	// provider now (ADR-0074 §4); the operation has no row of its own.
	AuditPaymentReconcileQueued AuditAction = "payment_reconcile_queued"
	// AuditOAuthClientDisabled and AuditOAuthClientEnabled: an administrator disabled an OAuth
	// client, which revokes all its tokens, or lifted the disablement (oauth_client_disablements
	// and oauth_client_disablement_lifts, ADR-0090 §1).
	AuditOAuthClientDisabled AuditAction = "oauth_client_disabled"
	AuditOAuthClientEnabled  AuditAction = "oauth_client_enabled"
	// AuditOAuthClientHostDenied and AuditOAuthClientHostAllowed: an administrator denied the
	// Client ID Metadata Documents of a host, which revokes the tokens of its clients, or lifted
	// the denial (oauth_client_host_denials and oauth_client_host_denial_lifts, ADR-0090 §1).
	AuditOAuthClientHostDenied  AuditAction = "oauth_client_host_denied"
	AuditOAuthClientHostAllowed AuditAction = "oauth_client_host_allowed"
	// AuditServiceClosureAnnounced, AuditServiceClosureWithdrawn, and AuditServiceClosureClosed:
	// a holder of manage_service_closure announced the closure of the service or changed its
	// dates, withdrew the announcement, or closed the server (service_closure_events, ADR-0088
	// §1). AuditServiceClosureDeliveryCompleted: the server recorded that the Delete of every
	// local account was delivered.
	AuditServiceClosureAnnounced         AuditAction = "service_closure_announced"
	AuditServiceClosureWithdrawn         AuditAction = "service_closure_withdrawn"
	AuditServiceClosureClosed            AuditAction = "service_closure_closed"
	AuditServiceClosureDeliveryCompleted AuditAction = "service_closure_delivery_completed"
	// AuditVoiceRoomEnded: a holder of manage_reports ended an open voice chat room
	// (voice_room_endings with the reason moderator, ADR-0100 §11); the source event is the
	// ending, whose ID is the room's.
	AuditVoiceRoomEnded AuditAction = "voice_room_ended"
	// AuditLoginProviderCreated: a holder of manage_login_providers set up an external login
	// provider (login_providers, ADR-0106 §2). AuditLoginProviderUpdated: its settings changed
	// (login_provider_revisions). AuditLoginProviderDeleted, AuditLoginProviderEnabled, and
	// AuditLoginProviderDisabled: it was deleted, enabled, or disabled
	// (login_provider_state_changes). AuditLoginProviderSecretRotated: it got a new client
	// secret (login_provider_secrets).
	AuditLoginProviderCreated       AuditAction = "login_provider_created"
	AuditLoginProviderUpdated       AuditAction = "login_provider_updated"
	AuditLoginProviderDeleted       AuditAction = "login_provider_deleted"
	AuditLoginProviderEnabled       AuditAction = "login_provider_enabled"
	AuditLoginProviderDisabled      AuditAction = "login_provider_disabled"
	AuditLoginProviderSecretRotated AuditAction = "login_provider_secret_rotated"
	// AuditLinkCardDomainFetchStopped, AuditLinkCardDomainImagesStopped, and
	// AuditLinkCardDomainRobotsIgnored: the link card crawler got a rule on a domain, or the rule of
	// the domain changed, to fetch nothing, to fetch no images, or to ignore its robots.txt.
	// AuditLinkCardDomainRuleRemoved: the rule of the domain was removed. The rows are
	// current values (link_card_domain_rules), so these entries have no source event.
	AuditLinkCardDomainFetchStopped  AuditAction = "link_card_domain_fetch_stopped"
	AuditLinkCardDomainImagesStopped AuditAction = "link_card_domain_images_stopped"
	AuditLinkCardDomainRobotsIgnored AuditAction = "link_card_domain_robots_ignored"
	AuditLinkCardDomainRuleRemoved   AuditAction = "link_card_domain_rule_removed"
	// AuditLinkCardRefetchQueued: a holder of manage_domains had the link card of a URL fetched
	// again; the operation has no row of its own.
	AuditLinkCardRefetchQueued AuditAction = "link_card_refetch_queued"
	// AuditInstanceMarkedAvailable: an operator cleared the failures of a remote server, so that
	// deliveries to it resume. The event of the health is its own record, which the entry does not
	// point at.
	AuditInstanceMarkedAvailable AuditAction = "instance_marked_available"
	// AuditDeliveryRevealed: a holder of manage_domains was shown the sender, the activity URI,
	// and the personal inbox that the admin API masks on a delivery to a remote server (ADR-0058
	// §9); the source event is the delivery, and the target its server.
	AuditDeliveryRevealed AuditAction = "delivery_revealed"
	// AuditAccountDeliveriesViewed: a holder of manage_domains listed the deliveries of one local
	// account to a remote server (ADR-0058 §9); the target is the account, its label the handle
	// and the server, and the operation has no row of its own.
	AuditAccountDeliveriesViewed AuditAction = "account_deliveries_viewed"
	// AuditDomainAllowAdded and AuditDomainAllowRemoved: a domain was added to the allowlist of
	// federation, and removed from it (ADR-0159 §8). The rows are resources that a removal
	// deletes (domain_allows), so these entries have no source event, except a removal while
	// federation_scope is allowlist, whose source is the allowlist_cutoffs row that it caused.
	AuditDomainAllowAdded   AuditAction = "domain_allow_added"
	AuditDomainAllowRemoved AuditAction = "domain_allow_removed"
	// AuditDomainListSubscriptionCreated, AuditDomainListSubscriptionUpdated, and
	// AuditDomainListSubscriptionDeleted: a moderator subscribed to a domain block list
	// (domain_list_subscriptions), changed its settings (domain_list_subscription_revisions), or
	// deleted it (domain_list_subscription_deletions), ADR-0159 §8.
	AuditDomainListSubscriptionCreated AuditAction = "domain_list_subscription_created"
	AuditDomainListSubscriptionUpdated AuditAction = "domain_list_subscription_updated"
	AuditDomainListSubscriptionDeleted AuditAction = "domain_list_subscription_deleted"
	// AuditDomainListDraftAccepted: a moderator accepted a draft of a subscription; the source
	// event is the action it issued or lifted, which has its own domain_action_issued or
	// domain_action_lifted entry. AuditDomainListDraftRejected: a moderator rejected a draft
	// (domain_list_draft_rejections).
	AuditDomainListDraftAccepted AuditAction = "domain_list_draft_accepted"
	AuditDomainListDraftRejected AuditAction = "domain_list_draft_rejected"
	// AuditDomainListFetchQueued: a moderator asked for a fetch of a subscribed list now; the
	// operation has no row of its own until the fetch (domain_list_fetches).
	AuditDomainListFetchQueued AuditAction = "domain_list_fetch_queued"
	// AuditEventCanceled: a holder of manage_reports cancelled an event (gathering_cancellations
	// with the reason moderator, ADR-0161 §14); the source event is the cancellation, whose ID is
	// the event's.
	AuditEventCanceled AuditAction = "event_canceled"
	// AuditExchangeRateAdded: a holder of manage_finance entered an exchange rate effective from a
	// date (exchange_rates with the source native, ADR-0067 §24).
	AuditExchangeRateAdded AuditAction = "exchange_rate_added"
)

// auditActions maps each action to the kind of its target, in the order of the schema's CHECK.
var auditActions = []struct {
	action AuditAction
	target AuditTargetKind
}{
	{AuditAccountActionIssued, AuditTargetAccount},
	{AuditAccountActionLifted, AuditTargetAccount},
	{AuditDomainActionIssued, AuditTargetDomain},
	{AuditDomainActionLifted, AuditTargetDomain},
	{AuditReportAssigned, AuditTargetReport},
	{AuditReportUnassigned, AuditTargetReport},
	{AuditReportResolved, AuditTargetReport},
	{AuditReportReopened, AuditTargetReport},
	{AuditReportNoteAdded, AuditTargetReport},
	{AuditReportForwarded, AuditTargetReport},
	{AuditRegistrationApproved, AuditTargetUser},
	{AuditRegistrationRejected, AuditTargetUser},
	{AuditSettingChanged, AuditTargetSetting},
	{AuditTextChanged, AuditTargetSetting},
	{AuditRuleAdded, AuditTargetRule},
	{AuditRuleRevised, AuditTargetRule},
	{AuditRuleMoved, AuditTargetRule},
	{AuditRuleRetired, AuditTargetRule},
	{AuditRoleGranted, AuditTargetRole},
	{AuditRoleRevoked, AuditTargetRole},
	{AuditRoleCreated, AuditTargetRole},
	{AuditRoleUpdated, AuditTargetRole},
	{AuditRoleDeleted, AuditTargetRole},
	{AuditAppealUpheld, AuditTargetAppeal},
	{AuditAppealOverturned, AuditTargetAppeal},
	{AuditAccountDeletionCanceled, AuditTargetAccount},
	{AuditRevealedPrivateData, AuditTargetAccount},
	{AuditSignupBlockAdded, AuditTargetSignupBlock},
	{AuditSignupBlockLifted, AuditTargetSignupBlock},
	{AuditHookDecisionApplied, AuditTargetHookDecision},
	{AuditHookDecisionOverridden, AuditTargetHookDecision},
	{AuditHookAppealUpheld, AuditTargetHookDecision},
	{AuditTwoFactorDisabled, AuditTargetAccount},
	{AuditPasswordResetLinkIssued, AuditTargetAccount},
	{AuditEmailSuppressionLifted, AuditTargetAccount},
	{AuditAccountMoved, AuditTargetAccount},
	{AuditCustomEmojiCreated, AuditTargetCustomEmoji},
	{AuditCustomEmojiImageReplaced, AuditTargetCustomEmoji},
	{AuditCustomEmojiCopied, AuditTargetCustomEmoji},
	{AuditCustomEmojiUpdated, AuditTargetCustomEmoji},
	{AuditCustomEmojiEnabled, AuditTargetCustomEmoji},
	{AuditCustomEmojiDisabled, AuditTargetCustomEmoji},
	{AuditCustomEmojiDeleted, AuditTargetCustomEmoji},
	{AuditWebhookCreated, AuditTargetWebhook},
	{AuditWebhookUpdated, AuditTargetWebhook},
	{AuditWebhookDeleted, AuditTargetWebhook},
	{AuditWebhookEnabled, AuditTargetWebhook},
	{AuditWebhookDisabled, AuditTargetWebhook},
	{AuditWebhookSecretRotated, AuditTargetWebhook},
	{AuditAnnouncementCreated, AuditTargetAnnouncement},
	{AuditAnnouncementUpdated, AuditTargetAnnouncement},
	{AuditAnnouncementPublished, AuditTargetAnnouncement},
	{AuditAnnouncementWithdrawn, AuditTargetAnnouncement},
	{AuditAnnouncementDeleted, AuditTargetAnnouncement},
	{AuditInviteCreated, AuditTargetInvite},
	{AuditInviteRevoked, AuditTargetInvite},
	{AuditRelayAdded, AuditTargetRelay},
	{AuditRelayFollowed, AuditTargetRelay},
	{AuditRelayUnfollowed, AuditTargetRelay},
	{AuditRelayRemoved, AuditTargetRelay},
	{AuditRelayAccepted, AuditTargetRelay},
	{AuditRelayRejected, AuditTargetRelay},
	{AuditStatusRefetchQueued, AuditTargetStatus},
	{AuditAccountStatusesRefetchQueued, AuditTargetAccount},
	{AuditDomainStatusesRefetchQueued, AuditTargetDomain},
	{AuditBillingImportQueued, AuditTargetBillingSource},
	{AuditCostItemCreated, AuditTargetCostItem},
	{AuditCostItemRelabeled, AuditTargetCostItem},
	{AuditCostItemPriceRevised, AuditTargetCostItem},
	{AuditCostItemEndChanged, AuditTargetCostItem},
	{AuditCostItemDeleted, AuditTargetCostItem},
	{AuditSupporterProgramEnabled, AuditTargetSupporterProgram},
	{AuditSupporterProgramDisabled, AuditTargetSupporterProgram},
	{AuditSupporterTipsEnabled, AuditTargetSupporterProgram},
	{AuditSupporterTipsRevised, AuditTargetSupporterProgram},
	{AuditSupporterTipsDisabled, AuditTargetSupporterProgram},
	{AuditSupporterPlanCreated, AuditTargetSupporterPlan},
	{AuditSupporterPlanRevised, AuditTargetSupporterPlan},
	{AuditSupporterPlanRetired, AuditTargetSupporterPlan},
	{AuditSupporterSubscriptionEnded, AuditTargetSupporterSubscription},
	{AuditCustomEmojiRequestSubmitted, AuditTargetCustomEmojiRequest},
	{AuditCustomEmojiRequestWithdrawn, AuditTargetCustomEmojiRequest},
	{AuditCustomEmojiRequestApproved, AuditTargetCustomEmojiRequest},
	{AuditCustomEmojiRequestRejected, AuditTargetCustomEmojiRequest},
	{AuditPaymentReconcileQueued, AuditTargetPaymentProvider},
	{AuditOAuthClientDisabled, AuditTargetOAuthClient},
	{AuditOAuthClientEnabled, AuditTargetOAuthClient},
	{AuditOAuthClientHostDenied, AuditTargetOAuthClientHost},
	{AuditOAuthClientHostAllowed, AuditTargetOAuthClientHost},
	{AuditServiceClosureAnnounced, AuditTargetInstance},
	{AuditServiceClosureWithdrawn, AuditTargetInstance},
	{AuditServiceClosureClosed, AuditTargetInstance},
	{AuditServiceClosureDeliveryCompleted, AuditTargetInstance},
	{AuditVoiceRoomEnded, AuditTargetVoiceRoom},
	{AuditLoginProviderCreated, AuditTargetLoginProvider},
	{AuditLoginProviderUpdated, AuditTargetLoginProvider},
	{AuditLoginProviderDeleted, AuditTargetLoginProvider},
	{AuditLoginProviderEnabled, AuditTargetLoginProvider},
	{AuditLoginProviderDisabled, AuditTargetLoginProvider},
	{AuditLoginProviderSecretRotated, AuditTargetLoginProvider},
	{AuditLinkCardDomainFetchStopped, AuditTargetLinkCardDomain},
	{AuditLinkCardDomainImagesStopped, AuditTargetLinkCardDomain},
	{AuditLinkCardDomainRobotsIgnored, AuditTargetLinkCardDomain},
	{AuditLinkCardDomainRuleRemoved, AuditTargetLinkCardDomain},
	{AuditLinkCardRefetchQueued, AuditTargetLinkCard},
	{AuditInstanceMarkedAvailable, AuditTargetDomain},
	{AuditDeliveryRevealed, AuditTargetDomain},
	{AuditAccountDeliveriesViewed, AuditTargetAccount},
	{AuditDomainAllowAdded, AuditTargetDomainAllow},
	{AuditDomainAllowRemoved, AuditTargetDomainAllow},
	{AuditDomainListSubscriptionCreated, AuditTargetDomainListSubscription},
	{AuditDomainListSubscriptionUpdated, AuditTargetDomainListSubscription},
	{AuditDomainListSubscriptionDeleted, AuditTargetDomainListSubscription},
	{AuditDomainListDraftAccepted, AuditTargetDomainListSubscription},
	{AuditDomainListDraftRejected, AuditTargetDomainListSubscription},
	{AuditDomainListFetchQueued, AuditTargetDomainListSubscription},
	{AuditEventCanceled, AuditTargetEvent},
	{AuditExchangeRateAdded, AuditTargetExchangeRate},
}

// AuditActions returns every audited operation, in the order of the schema's CHECK.
func AuditActions() []AuditAction {
	out := make([]AuditAction, len(auditActions))
	for i, a := range auditActions {
		out[i] = a.action
	}
	return out
}

// Target returns the kind of target of the action, and false for an unknown action.
func (a AuditAction) Target() (AuditTargetKind, bool) {
	for _, x := range auditActions {
		if x.action == a {
			return x.target, true
		}
	}
	return "", false
}

// Valid reports whether a is one of the audited operations.
func (a AuditAction) Valid() bool {
	_, ok := a.Target()
	return ok
}

// MaxAuditTargetLabel is the number of characters of an entry's target label that are kept.
const MaxAuditTargetLabel = 512

// ErrInvalidAuditEntry reports an audit log entry with a missing or invalid field.
var ErrInvalidAuditEntry = errors.New("moderation: invalid audit log entry")

// AuditEntry is one entry of the audit log (audit_log_entries, an event). It is never updated;
// only the retention cleanup deletes it (ADR-0058).
type AuditEntry struct {
	ID        string
	ActorKind AuditActorKind
	// ActorUserID is the user who performed the operation when ActorKind is AuditActorUser, and
	// "" otherwise.
	ActorUserID string
	Action      AuditAction
	TargetKind  AuditTargetKind
	TargetID    string
	// TargetLabel is the target's display name when the operation happened: a handle such as
	// @alice@example.com, a domain, or a setting's key.
	TargetLabel string
	// SourceEventID is the ID of the row of the source event (the action, the lift, the
	// revision); "" when the operation has no row of its own.
	SourceEventID string
	OccurredAt    time.Time
}

// AuditActor returns the actor of an operation that a moderator performs, given the user ID
// that the use cases take: the user, or the CLI for "".
func AuditActor(userID string) (AuditActorKind, string) {
	if userID == "" {
		return AuditActorCLI, ""
	}
	return AuditActorUser, userID
}

// TruncateAuditLabel returns the first MaxAuditTargetLabel characters of label.
func TruncateAuditLabel(label string) string {
	if utf8.RuneCountInString(label) <= MaxAuditTargetLabel {
		return label
	}
	return string([]rune(label)[:MaxAuditTargetLabel])
}

// Validate checks the invariants of a new entry: a known actor, action, and target of the
// action's kind, a user exactly for a user actor, and texts within their limits.
func (e AuditEntry) Validate() error {
	target, known := e.Action.Target()
	switch {
	case e.ID == "" || e.TargetID == "" || e.OccurredAt.IsZero():
		return fmt.Errorf("%w: a field is empty", ErrInvalidAuditEntry)
	case !e.ActorKind.Valid():
		return fmt.Errorf("%w: actor kind %q", ErrInvalidAuditEntry, e.ActorKind)
	case (e.ActorKind == AuditActorUser) != (e.ActorUserID != ""):
		return fmt.Errorf("%w: a user actor needs a user, and only a user actor has one", ErrInvalidAuditEntry)
	case !known:
		return fmt.Errorf("%w: action %q", ErrInvalidAuditEntry, e.Action)
	case e.TargetKind != target:
		return fmt.Errorf("%w: %s acts on a %s, not a %s", ErrInvalidAuditEntry, e.Action, target, e.TargetKind)
	case utf8.RuneCountInString(e.TargetLabel) > MaxAuditTargetLabel:
		return fmt.Errorf("%w: the target label is longer than %d characters", ErrInvalidAuditEntry, MaxAuditTargetLabel)
	}
	for _, s := range []string{e.TargetID, e.TargetLabel, e.SourceEventID, e.ActorUserID} {
		if !validText(s) {
			return fmt.Errorf("%w: a text is not valid UTF-8 or contains NUL", ErrInvalidAuditEntry)
		}
	}
	return nil
}
