// SPDX-License-Identifier: AGPL-3.0-only

// The presentational components shared across the features of the web client (ADR-0025 §2, §4): built on
// @my/design-system, they take their data as props and fetch nothing. They write no Tailwind class of their own.

export { usePostActionNames, type ActionNames } from "./action-names";
export {
  AccountChip,
  AccountPick,
  AccountFollow,
  AccountLine,
  AccountName,
  handleOf,
  isUnavailable,
  nameOf,
  sentenceHandleOf,
  type FollowState,
} from "./account";
export { BlockConfirm, type BlockConfirmProps } from "./block-confirm";
export {
  Column,
  FeedKeys,
  ListColumn,
  moveFocus,
  usePostStates,
  type ColumnPostStates,
  type ColumnProps,
  type ColumnStates,
  type ColumnTimeline,
  type ListColumnProps,
} from "./column";
export {
  ConversationAuthor,
  ConversationFaces,
  ConversationHead,
  ConversationLine,
  ConversationReply,
  ConversationText,
  type ConversationLineProps,
} from "./conversation";
export { translateContent, translatePlain, type TranslateText } from "./content-translation";
export { DeleteConfirm, type DeleteConfirmProps } from "./delete-confirm";
export {
  DraftCount,
  DraftList,
  DraftRow,
  DraftSection,
  DraftSections,
  localInput,
  localInstant,
  readerZone,
  ScheduleForm,
  ScheduleTime,
  scheduleTime,
  ScheduleZone,
  type DraftMark,
  type DraftRowProps,
  type ScheduleFormProps,
} from "./drafts";
export { plainText } from "./diff";
export { PostAccountCard, PostEventCard, PostStatusCard } from "./page-cards";
export { EditHistory, type EditHistoryProps, type PostEdit } from "./edit-history";
export { EventListLine, useGoingCount, type EventShown } from "./event-line";
export {
  eventMoment,
  eventWhen,
  useEventMoment,
  useEventTime,
  useEventWhen,
  useMomentLine,
  zonePlace,
  type EventMoment,
  type EventSpan,
  type EventTimed,
  type EventWhen,
} from "./event-time";
export {
  KnownPeopleNote,
  UnlistedNote,
  useKnownPeopleWords,
  useUnlistedWords,
  type KnownPeople,
  type KnownPeoplePlace,
} from "./known-people";
export { languageName } from "./locale";
export { muteDurations, MuteDurationItems, useMuteForTitle, type MuteDuration } from "./mute-duration";
export {
  accountMovePath,
  accountPath,
  accountStatusPath,
  adminPath,
  autoDeletePath,
  dataExportPath,
  displaySettingsPath,
  eventBoardPath,
  eventCoorganizersPath,
  eventEditPath,
  eventInvitationsPath,
  eventNewPath,
  eventPath,
  eventRemindersPath,
  eventsPath,
  followRequestsPath,
  hashtagPath,
  heldOfPath,
  heldPath,
  moderatedAccountPath,
  moderationPath,
  notificationActorPath,
  notificationPath,
  notificationSettingsPath,
  reactorsPath,
  reportPath,
  reportQueuePath,
  aboutPagePath,
  commercePagePath,
  costsPagePath,
  ratesPagePath,
  crawlerPagePath,
  privacyPagePath,
  statusPath,
  supporterSettingsPath,
  supportersPagePath,
  supporterTipPath,
  tagPath,
  termsPagePath,
  voiceHistoryPath,
  voiceInvitationsPath,
  voiceOpenPath,
  voiceRoomPath,
  voiceRoomSettingsPath,
  voiceRoomsPath,
  waitingPath,
  type NotificationTarget,
} from "./paths";
export { PollCard, PollOption, PollOptions } from "./compose";
export {
  FieldList,
  MetaCount,
  MetaLine,
  NoteEditor,
  NoteLine,
  ProfileHead,
  TagList,
  type ProfileHeadProps,
} from "./profile";
export {
  Post,
  PostLinkCard,
  useNeighborsName,
  type PostAction,
  type PostPicker,
  type PostProps,
  type PostSubmenu,
  type TranslationFailure,
} from "./post";
export {
  excerptHtml,
  PostContent,
  ServerDomain,
  type CardPage,
  type ContentEmoji,
  type PostContentProps,
} from "./post-content";
export { isRemote, QuoteContext, ReplyContext } from "./post-context";
export { PostDetails } from "./post-details";
export { FilterSentence } from "./post-filter";
export {
  reportDraft,
  ReportPanel,
  reportPanelLimits,
  type ReportAccount,
  type ReportAfter,
  type ReportMute,
  type ReportCategory,
  type ReportDraft,
  type ReportPanelProps,
  type ReportPost,
  type ReportPosts,
  type ReportRule,
  type ReportTarget,
} from "./report";
export type {
  PostAccount,
  PostEvent,
  PostFiltered,
  PostLinkedAccount,
  PostLinkedStatus,
  PostMedia,
  PostMention,
  PostTag,
  PostReaction,
  PostStatus,
  PostTranslation,
  PostVisibility,
  PostVoiceRoom,
  RoomIcon,
} from "./status";
export {
  RoomCaption,
  roomIcon,
  useHeadcount,
  VoiceRoomCard,
  VoiceRoomEntryLine,
  VoiceRoomLine,
  type RoomEntryShown,
  type RoomShown,
} from "./voice-room";
export { ReactorsTitle, WhoReacted, type Reactors } from "./who-reacted";
