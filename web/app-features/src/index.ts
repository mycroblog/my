// SPDX-License-Identifier: AGPL-3.0-only

// The features of the web client (ADR-0025 §2–§4), a directory each: what a screen of the app places, built from
// @my/app-components and fed by @my/app-data. A feature imports no other feature; the app wires them together.

export { parseAuthPage, type AuthPage, type ScreenName } from "./auth/data";
export { AnnouncementList, AnnouncementPage, useAnnouncementTitle } from "./announcements/announcements";
export { loadAnnouncement, loadAnnouncements } from "./announcements/load";
export { AuthScreen } from "./auth/screen";
export { descriptionParts } from "./events/description";
export { EventCreateScreen, EventEditScreen } from "./events/editor";
export { EventScreen, EventVisitor, useEventTitle, type EventTab } from "./events/event";
export { loadEvent } from "./events/load";
export { EventCoorganizersScreen, EventInvitationsScreen } from "./events/invitations";
export { EventsScreen } from "./events/list";
export { loadEvents } from "./events/load";
export type { JoinRoom } from "./events/places";
export { AboutBack, CrawlerView, DocumentView, useAboutTitle, type DocumentRead } from "./about/document";
export { AboutView, AboutWaiting, type AboutDomains, type AboutViewProps } from "./about/page";
export { FundingMeterView } from "./finance/meter";
export { PeriodStatement } from "./finance-totals";
export { monthParam, type MonthPlace } from "./finance/month";
export { useSampleWords, type SampleWords } from "./sample-words";
export { useMoney } from "./supporter-words";
export { PublicFinanceScreen } from "./finance/public";
export { ExchangeRatesScreen, rateText } from "./finance/rates";
export { FinanceScreen } from "./finance/viewer";
export {
  CallUnavailableError,
  currentCall,
  inCall,
  joinCall,
  lastCallEnd,
  leaveCallBeforeSignOut,
  openCall,
  runCallsOn,
  useLastCallEnd,
  useVoiceCall,
  useVoiceCallState,
  type CallRuntime,
} from "./call/calls";
export { CallEnds } from "./call/ends";
export { cohostLimit, hostOperations, hostsOthers, mayActOn, opKey } from "./call/host";
export { VoiceInvitations } from "./call/invitations";
export { askLeave, clearLeaveAsk, leaveNeedsChoice, useLeaveAsk } from "./call/leave-ask";
export { useVoiceRoomTitle, VoiceRoomScreen, VoiceRoomVisitor } from "./call/room";
export { loadVoiceRoom } from "./call/load";
export { dismissRoomEnd, joinRoom, openRoom, useRoomEnd, type RoomEnd } from "./call/room-end";
export { VoiceRoomOpen, VoiceRoomSettingsScreen } from "./call/room-form";
export { VoiceRooms } from "./call/rooms";
export { loadVoiceRooms } from "./call/load";
export {
  endCall,
  enterCall,
  leaveCall,
  muteCall,
  resumeCallPlayback,
  updateCall,
  useCall,
  type Call,
  type CallControls,
} from "./call/store";
export {
  grantRenewalLead,
  heartbeatInterval,
  heartbeatTtl,
  reactionDuration,
  roomGrant,
  systemClock,
  VoiceCall,
  type CallEnd,
  type CallPhase,
  type Clock,
  type MicFailure,
  type ShownReaction,
  type VoiceCallRuntime,
  type VoiceCallState,
} from "./call/voice-call";
export { ClosedScreen, type ClosedScreenProps } from "./closure/closed";
export {
  ArticleEditor,
  ArticleView,
  type ArticleEditorProps,
  type ArticleLeaving,
  type ArticleOpening,
  type ArticleSpecimen,
  type ArticleViewProps,
} from "./compose/article";
export { emptyArticle, type ArticleDraft } from "./compose/article-model";
export {
  conversationPath,
  ConversationList,
  ConversationView,
  newConversationPath,
  type ConversationReplyTo,
} from "./conversations/conversations";
export { loadConversation, loadConversations } from "./conversations/load";
export { NewConversation, type NewConversationCompose } from "./conversations/new-conversation";
export { DraftsView, type DraftsState, type DraftsViewProps } from "./compose/drafts";
export { InPlaceReply, type InPlaceReplyProps } from "./compose/in-place";
export { NewMessageBox, type NewMessageBoxProps } from "./compose/new-message";
export { ComposeLayer, type ComposeLayerProps, type ComposeSpecimen } from "./compose/layer";
export {
  emptyDraft as emptyComposeDraft,
  filledDraft as filledComposeDraft,
  type Draft as ComposeDraft,
  type Fill as ComposeFill,
  type Handed as ComposeHanded,
  type Left as ComposeLeft,
  type Opening as ComposeOpening,
  type Target as ComposeTarget,
} from "./compose/model";
export { parseShare, sharedText, type Shared, type SharedTo } from "./compose/share";
export { useSharedOpening } from "./compose/use-share";
export { followOf, parseIntent, type Intent } from "./intent/intent";
export { formatParts } from "./slots";
export { LatestNotifications } from "./notifications/latest";
export { Notifications } from "./notifications/notifications";
export { loadNotifications } from "./notifications/load";
export { Held, HeldOf } from "./notifications/held";
export { loadHeld, loadHeldOf } from "./notifications/load";
export { WaitingRequests } from "./notifications/waiting";
export { loadWaitingRequests } from "./notifications/load";
export { FollowRequests } from "./notifications/follow-requests";
export { loadFollowRequests } from "./notifications/load";
export { PostActions, type ComposeRequest } from "./post-actions";
export { inAnotherLanguage, TranslatablePost, usePostTranslation, type PostTranslationState } from "./post-translation";
export { ReportDialog, reportRequest, type ReportAct, type ReportSubject } from "./report";
export { Follows } from "./profile/follows";
export { loadFollows } from "./profile/load";
export { OwnProfile, Profile, useProfileTitle } from "./profile/profile";
export { loadOwnProfile, loadProfile } from "./profile/load";
export { OwnApp, useOwnAppTitle } from "./settings/apps/app";
export { loadOwnApp } from "./settings/apps/load";
export { loadAppsSettings } from "./settings/apps/load";
export { AuthorizedAppScreen, useAuthorizedAppTitle } from "./settings/apps/authorized";
export { appsPath, appsPaths, useAppsTitle, type AppScreenProps } from "./settings/apps/parts";
export { AppRegister } from "./settings/apps/register";
export { loadAppRegister } from "./settings/apps/load";
export { AppToken } from "./settings/apps/token";
export {
  confirmationKeptKey,
  forgetConfirmationKept,
  useConfirmation,
  useProviderReturn,
  type ConfirmationAct,
  type ConfirmationOptions,
  type Confirmed,
} from "./settings/confirmation";
export {
  ProfileAvatarField,
  profileEditPath,
  ProfileNameField,
  usePickedPicture,
  useProfileIdentity,
  type PickedPicture,
  type ProfileIdentity,
} from "./profile-identity";
export {
  loadSettingsEntry,
  loadSettingsFacts,
  settingsEntries,
  type SettingsAddress,
  type SettingsEntry,
  type SettingsEntryProps,
  type SettingsFacts,
  type SettingsGroupId,
  type SettingsSessionProps,
  type SettingsSubProps,
} from "./settings/entries";
export { InviteCreate } from "./settings/invites/create";
export { OwnInviteScreen, useOwnInviteTitle, type InviteScreenProps } from "./settings/invites/invite";
export { loadInvitesSettings } from "./settings/invites/load";
export { invitesPath, invitesPaths, useInviteCreateTitle } from "./settings/invites/parts";
export { securityPath, securityPaths, useSecurityTitle } from "./settings/security/parts";
export { SecurityPasskey } from "./settings/security/passkey";
export { SecurityPassword } from "./settings/security/password";
export { SecuritySettings } from "./settings/security/security";
export { loadSecuritySettings } from "./settings/security/load";
export { SecurityTwoFactor } from "./settings/security/two-factor";
export { SupporterTip, useSupporterTipTitle } from "./settings/supporter-tip";
export { loadSupporterTip } from "./settings/load";
export { SupportersScreen } from "./supporters/page";
export { loadSupporters } from "./supporters/load";
export {
  ModerationActionScreen,
  useModerationActionTitle,
  type ModerationActionProps,
} from "./settings/account-action";
export { loadModerationAction } from "./settings/load";
export { AccountStatusScreen, useAccountStatusTitle } from "./settings/account-status";
export { loadAccountStatus } from "./settings/load";
export { AccountExportScreen, useAccountExportTitle } from "./settings/account-export";
export { loadAccountExport } from "./settings/load";
export { AccountImportScreen, useAccountImportTitle } from "./settings/account-import";
export { loadAccountImport } from "./settings/load";
export {
  AccountAutoDelete,
  useAccountAutoDeleteTitle,
  type AccountAutoDeleteProps,
} from "./settings/account-auto-delete";
export { loadAccountAutoDelete } from "./settings/load";
export { AccountAliasesScreen, useAccountAliasesTitle } from "./settings/account-aliases";
export { loadAccountAliases } from "./settings/load";
export { AccountMoveScreen, useAccountMoveTitle } from "./settings/account-move";
export { loadAccountMoveSettings } from "./settings/load";
export { NavigationOrderScreen, useNavigationOrderTitle, type NavigationOrderScreenProps } from "./settings/navigation";
export { loadNavigationOrderScreen } from "./settings/load";
export type { NavigationPlaces } from "./nav-order";
export {
  AccountDeactivateScreen,
  AccountDeleteScreen,
  useAccountDeactivateTitle,
  useAccountDeleteTitle,
} from "./settings/account-end";
export { loadAccountDeactivateSettings, loadAccountDeleteSettings } from "./settings/load";
export { ProfileEdit, useProfileEditTitle, type ProfileEditProps } from "./settings/profile-edit";
export { loadProfileEdit } from "./settings/load";
export { FilterEdit, useFilterEditTitle, type FilterEditProps } from "./settings/filter-edit";
export { loadFilterEdit } from "./settings/load";
export { RelationshipListScreen, useRelationshipListTitle } from "./settings/relationships";
export { loadRelationshipSettings } from "./settings/load";
export { SettingsBeside, settingsEntryPath, settingsFactsWaitMs, SettingsIndex } from "./settings/menu";
export {
  SettingsEntryScreen,
  SettingsMissing,
  useSettingsTitle,
  type SettingsEntryScreenProps,
} from "./settings/screen";
export {
  SignedOutDialog,
  SignOutDialog,
  type SignedOutDialogProps,
  type SignOutDialogProps,
} from "./settings/sign-out";
export { UnsavedSettings } from "./settings/unsaved";
export { ReactorList } from "./thread/reactors";
export { loadReactors } from "./thread/load";
export { Thread } from "./thread/thread";
export { loadThread } from "./thread/load";
export { HomeTimeline } from "./timeline/home";
export { loadHomeTimeline } from "./timeline/load";
export { PublicTimeline } from "./timeline/public";
export { loadPublicTimeline } from "./timeline/load";
export { Bookmarks } from "./timeline/bookmarks";
export { loadBookmarks } from "./timeline/load";
export { Favourites } from "./timeline/favourites";
export { loadFavourites } from "./timeline/load";
export { ListIndex, ListTimeline } from "./timeline/lists";
export { loadLists, loadListTimeline } from "./timeline/load";
export { FindPeople } from "./people/people";
export { loadPeople } from "./people/load";
export { Search } from "./search/search";
export { ListMembers } from "./timeline/list-members";
export { loadListMembers } from "./timeline/load";
export { TagTimeline } from "./timeline/tag";
export { loadTagTimeline } from "./timeline/load";
export { useWelcomeTitle, Welcome, type WelcomeProps, type WelcomeSpecimen } from "./welcome/welcome";
export {
  loadStaffEntry,
  loadStaffFacts,
  staffEntries,
  staffEntryPath,
  staffHref,
  staffRootPath,
  useStaffEntries,
  useStaffEntry,
  useStaffFacts,
  useStaffWaiting,
  type StaffAddress,
  type StaffArea,
  type StaffEntry,
  type StaffEntryProps,
  type StaffFacts,
  type StaffSearch,
  type StaffUnderProps,
} from "./staff/entries";
export { queueHref, ReportQueueBeside, ReportQueueScreen, reportHref } from "./staff/reports/queue";
export { queueOf } from "./staff/reports/load";
export { ReportScreen, useReportTitle, type ReportScreenProps } from "./staff/reports/report";
export { DomainActionScreen, useDomainActionTitle } from "./staff/domains/actions";
export { NewDomainActionScreen, SuspendConfirm, type NewDomainActionProps } from "./staff/domains/action-form";
export { DomainAllowsScreen } from "./staff/domains/allowed";
export { AuditSentence } from "./staff/domains/audit";
export { DomainImportScreen } from "./staff/domains/import";
export {
  auditLogPath,
  domainActionPath,
  domainActionsPath,
  domainAllowsPath,
  domainImportPath,
  domainListPath,
  domainListsPath,
  newDomainActionPath,
  newDomainListPath,
  remoteServerPath,
  remoteServersPath,
} from "./staff/domains/parts";
export { RemoteServerScreen, serverDomainOf, type RemoteServerScreenProps } from "./staff/domains/servers";
export {
  DomainListScreen,
  DomainListsScreen,
  NewDomainListScreen,
  useDomainListTitle,
  type DomainListScreenProps,
} from "./staff/domains/subscriptions";
export { loadDomainListsScreen } from "./staff/domains/load";
export { StaffMissing, StaffRoot } from "./staff/root";
export { StaffEntryScreen, useStaffTitle, type StaffEntryScreenProps } from "./staff/screen";
export { adminRolePath, adminRolesPath, NewRoleScreen, RoleScreen } from "./staff/server/roles";
export { AnnouncementScreen, NewAnnouncementScreen } from "./staff/server/announcement";
export { WebhookScreen } from "./staff/server/webhook";
export { adminWebhookPath, adminWebhooksPath, NewWebhookScreen } from "./staff/server/webhooks";
export { WebhookSecretSpecimen } from "./staff/server/webhook-form";
export { EmojiScreen, NewEmojiScreen } from "./staff/server/emoji-item";
export { adminEmojiPath, adminEmojiRequestsPath, adminEmojisPath, newAdminEmojiPath } from "./staff/server/emoji-parts";
export { AdminEmojiRequestsScreen } from "./staff/server/emoji-requests";
export { loadEmojiRequestsScreen } from "./staff/server/load";
export {
  CustomEmojiSettings,
  EmojiRequestScreen,
  OwnEmojiScreen,
  useEmojiRequestTitle,
  useOwnEmojiTitle,
} from "./settings/custom-emojis";
export { loadCustomEmojiSettings } from "./settings/load";
export { SupportersAdminScreen } from "./staff/supporters/program";
export { loadSupportersAdmin } from "./staff/supporters/load";
export {
  inputOfReason,
  planRoles,
  PlanCreateScreen,
  PlanListScreen,
  PlanScreen,
  usePlanTitle,
} from "./staff/supporters/plans";
export { loadPlanCreate, loadPlans } from "./staff/supporters/load";
export { supportersPaths } from "./staff/supporters/parts";
export { SubscriptionListScreen, SubscriptionScreen, useSubscriptionTitle } from "./staff/supporters/subscriptions";
export { loadSubscription, loadSubscriptionList, subscriptionsOf } from "./staff/supporters/load";
export { CostItemScreen, useCostItemTitle } from "./staff/finance/cost";
export { loadCostItemScreen } from "./staff/finance/load";
export { CostItemCreateScreen, CostItemsScreen } from "./staff/finance/costs";
export { loadCostItemsScreen } from "./staff/finance/load";
export { BillingImportsScreen } from "./staff/finance/imports";
export { loadBillingImportsScreen } from "./staff/finance/load";
export { IncomeAdminScreen } from "./staff/finance/income";
export { FinanceAdminScreen } from "./staff/finance/overview";
export { FinanceTotalsScreen } from "./staff/finance/totals";
export { financePaths } from "./staff/finance/parts";
export {
  AdminExchangeRatesScreen,
  ExchangeRatePairScreen,
  rateWarningsOf,
  useExchangeRatePairTitle,
  useExchangeRatesTitle,
  useRateWarnings,
  type RateWarning,
} from "./staff/finance/rates";
export { loadExchangeRatePairScreen, loadExchangeRatesScreen, ratePairOf } from "./staff/finance/load";
export { FinancePublicationScreen } from "./staff/finance/publication";
export { loadFinancePublication } from "./staff/finance/load";
export { AdminDocumentScreen, useAdminDocumentTitle } from "./staff/documents";
export { loadAdminDocument } from "./staff/load";
export { LoginProviderScreen, NewLoginProviderScreen, useLoginProviderTitle } from "./staff/login-providers";
export { loadLoginProviders } from "./staff/load";
export { OAuthHostsScreen } from "./staff/oauth-apps";
export { loadOAuthHosts } from "./staff/load";
export { NewRelayScreen, RelayScreen, useRelayTitle } from "./staff/relays";
export { loadRelays } from "./staff/load";
export { NewRuleScreen, RuleScreen } from "./staff/rules";
export { loadRules } from "./staff/load";
export type { AdminSubProps } from "./staff/settings/parts";
export { AdminSettingsTopicScreen, useAdminSettingsTopicTitle } from "./staff/settings/screen";
export { loadAdminSettingsTopic } from "./staff/settings/load";
export { TranslationSettingsScreen } from "./staff/settings/translation";
export { loadTranslationSettings } from "./staff/settings/load";
export { loadUnderOperations } from "./staff/operations/entries";
export { errorGroupPath, ErrorGroupScreen, useErrorGroupTitle } from "./staff/operations/errors";
export { loadError } from "./staff/operations/load";
export {
  ClearJobsConfirm,
  DeleteJobConfirm,
  failedJobsPath,
  JobListScreen,
  jobPath,
  jobQueuePath,
  JobScreen,
  jobsListPath,
  useJobListTitle,
  useJobTitle,
} from "./staff/operations/jobs";
export { loadJob, loadJobList } from "./staff/operations/load";
export { LinkCardRuleScreen, NewLinkCardRuleScreen, useLinkCardRuleTitle } from "./staff/operations/link-cards";
export { loadLinkCardDomains } from "./staff/operations/load";
export { UXMeasurementsScreen } from "./staff/operations/ux";
export { loadUXScreen } from "./staff/operations/load";
export { ThemeDraftScreen, useThemeDraftTitle } from "./staff/theme/draft";
export { ClosureAnnouncementScreen, useClosureAnnouncementTitle } from "./staff/closure/announce";
export { ClosureCloseScreen, useClosureCloseTitle } from "./staff/closure/close";
export { loadClosureClose } from "./staff/closure/load";
export { loadClosure } from "./staff/closure/load";
export { usePassed } from "./staff/closure/passed";
export { loadTheme } from "./staff/theme/load";
export {
  accountPagePath,
  AccountScreen,
  useModeratedAccountTitle,
  type AccountPage,
  type AccountScreenProps,
} from "./staff/accounts/account";
export { AccountActionScreen, useAccountActionTitle, type AccountActionScreenProps } from "./staff/accounts/actions";
export { appealHref, AppealScreen, useAppealTitle, type AppealScreenProps } from "./staff/accounts/appeals";
export { loadUnderEntry, useUnderTitle } from "./staff/accounts/entries";
export {
  HookAppealScreen,
  HookAppealsScreen,
  hookAppealsPath,
  HookDecisionScreen,
  useHookAppealTitle,
  useHookDecisionTitle,
} from "./staff/accounts/hooks";
export { NewInviteScreen } from "./staff/accounts/invites";
export {
  ImportSignupBlocksScreen,
  NewSignupBlockScreen,
  SignupBlockScreen,
  signupBlockPath,
  signupBlocksPath,
  useSignupBlockTitle,
} from "./staff/accounts/signup-blocks";
