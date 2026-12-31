// SPDX-License-Identifier: AGPL-3.0-only

// The design system of the web client (ADR-0025 §2–§6): its components, on React Aria Components, styled with
// Tailwind from the tokens of @my/design-tokens, and its icons. An app loads @my/design-system/styles.css once, with
// @my/design-system/emoji.css, the self-hosted Noto Color Emoji (ADR-0091 §9), and places React Aria's I18nProvider,
// from which every part reads the locale and the direction (locale.ts), and the TimeZoneProvider, from which it reads
// the zone of the dates and times it shows (zone.tsx). It calls claimPressableStyle before it renders, so that React
// Aria puts no style in the head that the shell's policy refuses (pressable-style.ts).

export { Avatar, type AvatarProps, type AvatarSize } from "./avatar";
export {
  Button,
  IconLink,
  LinkButton,
  markedSurface,
  raisedSurface,
  TextButton,
  TextLink,
  type ButtonKind,
  type ButtonProps,
  type ButtonSize,
  type LinkButtonProps,
  type TextButtonProps,
} from "./button";
export {
  Placeholder,
  type PlaceholderAction,
  type PlaceholderDoor,
  type PlaceholderEmpty,
  type PlaceholderPlace,
  type PlaceholderProps,
  type PlaceholderShape,
  type PlaceholderState,
} from "./placeholder";
export { Badge, Chip, ChipLink, ChipRow, type BadgeHue, type ChipProps } from "./chip";
export { BannerHead } from "./banner-head";
export { QuietLink } from "./quiet-link";
export {
  AttachButton,
  AttachmentList,
  AttachmentRow,
  CharCount,
  ChoiceSelect,
  ComposerFrame,
  ComposerText,
  PollSettings,
  ToolText,
  UndoNotice,
  WarningField,
  type AttachmentRowProps,
  type Choice,
  type ComposerDrop,
  type ComposerFrameProps,
} from "./composer";
export {
  ComposerOnScreen,
  ComposerOnScreenRoom,
  focusUnderComposer,
  type ComposerOnScreenProps,
} from "./composer-on-screen";
export { SuggestionList, type Suggestion, type SuggestionListProps } from "./suggestions";
export {
  ContentBody,
  ContentLink,
  CustomEmoji,
  UrlPart,
  type ContentBodyProps,
  type ContentLinkKind,
  type ContentLinkProps,
  type CustomEmojiProps,
  type UrlPartProps,
} from "./content";
export {
  ConfirmDialog,
  PanelDialog,
  ReauthDialog,
  type ConfirmDialogProps,
  type PanelDialogProps,
  type ReauthDialogProps,
} from "./dialog";
export { Disclosure, type DisclosureProps } from "./disclosure";
export {
  DiffMedia,
  DiffText,
  Version,
  VersionList,
  type DiffImage,
  type DiffKind,
  type DiffMarks,
  type DiffPart,
  type VersionProps,
} from "./history";
// The picker itself is a chunk of its own, loaded when first wanted: the entry holds its types and where it opens.
export type { EmojiPickerLabels, EmojiPickerProps, EmojiSection, PickerEmoji } from "./emoji-picker";
export {
  LazyEmojiPicker as EmojiPicker,
  EmojiPickerPopover,
  EmojiPickerSheet,
  EmojiPickerSurface,
  preloadEmojiPicker,
  preloadEmojiPickerWhenIdle,
} from "./emoji-picker-overlay";
export { ModalPresence } from "./modal";
export {
  ActionRow,
  Byline,
  CaptionLine,
  CaptionName,
  Embed,
  Entry,
  LivePart,
  Stamp,
  type BylineProps,
  type CaptionLineProps,
  type EntryProps,
  type StampProps,
} from "./entry";
export { Feed, FeedItem, FeedNotice, moveFeedFocus, showNewest, type FeedProps, type NewItems } from "./feed";
export { FeedPulls } from "./pull";
export { Faces, type FacesProps } from "./faces";
export {
  BareTextArea,
  CheckField,
  DateTimeField,
  FieldError,
  FieldLabel,
  FieldNote,
  focusOnLoadAttribute,
  focusRefusedField,
  Form,
  FormAccount,
  FormActions,
  FormAlert,
  FormBadge,
  FormCaution,
  FormChoice,
  FormHead,
  FormLink,
  FormLinks,
  FormList,
  FormRows,
  FormOthers,
  FormPage,
  FormPageFooter,
  FormSection,
  FormText,
  GlyphLabel,
  Mark as ServerMark,
  NestedFields,
  TextField,
  WidgetSlot,
  type FormPageProps,
  type FormPageServer,
  type TextFieldProps,
} from "./form-page";
export {
  FediverseFigure,
  LandingActions,
  LandingFacts,
  LandingFooter,
  LandingFrame,
  LandingHero,
  LandingIntro,
  LandingJoin,
  LandingSection,
  LandingTiles,
  SceneBubbles,
  SceneCard,
  SceneCode,
  SceneDate,
  SceneFace,
  SceneFloat,
  SceneHead,
  SceneLine,
  SceneMenu,
  ScenePhone,
  ScenePlans,
  SceneRules,
  SceneStack,
  type LandingPicture,
  type SceneReaction,
} from "./landing";
export { IconButton, type IconButtonProps } from "./icon-button";
export { PairField, PairList, type PairFieldProps } from "./pair-field";
export { lightSurfaceColor, PictureField, type PictureFieldProps } from "./picture-field";
export { FileField, type FileFieldProps } from "./file-field";
export { Icon, icons, type IconName, type IconPlace } from "./icons";
export { whenIdle } from "./idle";
export { catalogReader, type Catalog, type CatalogReader, type Loaders, type Strings } from "./locale";
export {
  ArticleBrief,
  ArticleCard,
  ArticleCover,
  ArticleParts,
  ArticleTable,
  ArticleText,
  ArticleTitle,
  useArticleKind,
  type ArticleCardProps,
  type ArticleCoverImage,
} from "./article";
export {
  ArticleDetails,
  ArticleField,
  ArticleFrame,
  ArticleLimits,
  ArticleMode,
  ArticlePane,
  ArticlePreview,
  ArticleTextArea,
  ArticleTitleInput,
  CoverAdd,
  CoverRemove,
  CoverRow,
  TagInput,
  type ArticleFrameProps,
} from "./article-editor";
export { LinkCard, type LinkCardProps } from "./card";
export { PageCard, type PageCardProps } from "./page-card";
export { AudioRow, FileLink, MediaGrid, playTime, type MediaGridProps, type MediaItem, type MediaKind } from "./media";
export { pictureSize, usePictureSize, type PictureSize } from "./picture-size";
export { MediaViewer, type MediaViewerProps } from "./viewer";
export { InlinePrompt, type InlinePromptProps } from "./prompt";
export { Switch, type SwitchProps } from "./switch";
export {
  AccountPickRow,
  AccountRow,
  FoundRows,
  RowItem,
  RowList,
  ResultGroup,
  BackButton,
  BackLead,
  ButtonPair,
  Excerpt,
  FacesRow,
  Fold,
  GroupHeading,
  ListTitle,
  NoticeCaption,
  NoticeLine,
  OpenRow,
  PressRow,
  ScreenHead,
  ScreenStack,
  ScreenTitle,
  SentenceName,
  StateText,
  TabRow,
  UnreadMark,
  type FacesRowProps,
  type NoticeLineProps,
  type ScreenTitleProps,
  type TabRowProps,
} from "./list";
export {
  MenuButton,
  MenuGroup,
  MenuHead,
  MenuItem,
  MenuPanel,
  FormPopup,
  MenuSheet,
  MenuSurface,
  useHeaded,
  type MenuPlacement,
  type MenuSurfaceProps,
} from "./menu";
export {
  ChoiceField,
  ChoiceList,
  ChoiceMark,
  SegmentChoice,
  ShareBar,
  type ChoiceItem,
  type SegmentOption,
} from "./choice";
export {
  FinanceRow,
  FinanceTable,
  type FinanceCell,
  type FinanceColumn,
  type FinanceConverted,
  type FinanceFigure,
  type FinanceFigures,
  type FinanceRowProps,
  type FinanceTableProps,
} from "./finance";
export { FactList, FigureTiles, type Fact, type Figure } from "./facts";
export { CodeText } from "./code-text";
export { LogEntry, LogList, type LogEntryProps } from "./log";
export { ColorField, type ColorFieldProps, type ColorPair, type SchemeColors } from "./color-field";
export {
  Money,
  PlanCard,
  PlanList,
  SubscriptionState,
  type PlanCardProps,
  type SubscriptionStateKind,
} from "./supporter";
export { Box, Pin, Row, Spoken, Stack } from "./layout";
export { DetailLines, GlyphText, ThreadFocus, ThreadReply } from "./thread";
export {
  routerTransitions,
  runTransition,
  Shared,
  transitionKinds,
  transitionTypes,
  type TransitionKind,
} from "./motion";
export { ImagesMove, motionReduced, useImagesMove, useMotionReduced } from "./reduced-motion";
export type { Binding, Keymap, Scope } from "./keys";
export {
  CallBar,
  Frame,
  FrameAction,
  FrameActions,
  FrameAside,
  FrameBanner,
  FrameBanners,
  FrameDock,
  FrameFold,
  FrameFoot,
  FrameFooter,
  FrameHead,
  FrameHeading,
  FrameMain,
  FrameMark,
  FramePanel,
  FrameSection,
  FrameSide,
  FrameStream,
  focusFrameHeading,
  Meter,
  NavItem,
  NavList,
  NavMenu,
  SectionLine,
  SectionList,
  SectionNote,
  Toast,
  type StreamState,
} from "./shell";
export {
  HeadcountMark,
  ParticipantGrid,
  ParticipantTile,
  ReactionFlow,
  RoomControl,
  RoomCard,
  RoomControls,
  RoomLine,
  RoomTitle,
  type Headcount,
  type ParticipantSize,
  type ParticipantTileProps,
  type Reaction,
  type RoomCardProps,
  type RoomControlProps,
  type RoomLineProps,
  type RoomPerson,
} from "./voice";
export { RaisedHands, StatusLines, type RaisedHand, type RaisedHandsProps, type StatusLine } from "./voice-hands";
export { MicrophoneCheck, MicrophoneLevel, type WatchLevel } from "./voice-level";
export {
  AnswerChoice,
  CandidateRow,
  CandidateTable,
  EventLine,
  EventTime,
  PlaceLine,
  PlaceList,
  type Answer,
  type AnswerChoiceProps,
  type CandidateRowProps,
  type CandidateTableProps,
  type EventLineProps,
  type EventState,
  type EventTimeProps,
  type OutLink,
  type PlaceKind,
  type PlaceLineProps,
} from "./event";
export { EventDescription, type DescriptionPart } from "./event-description";
export { SearchField, type SearchFieldProps } from "./search-field";
export { RecipientChip, RecipientField, type RecipientChipProps, type RecipientFieldProps } from "./recipient-field";
export { claimPressableStyle } from "./pressable-style";
export { moveItemFocus } from "./rows";
export { SaveState, type SaveStateProps } from "./save-state";
export { PromptBar, type PromptBarProps } from "./prompt-bar";
export { QrFrame } from "./qr-frame";
export {
  NumberField,
  Select,
  type NumberFieldProps,
  type SelectGroup,
  type SelectOption,
  type SelectProps,
} from "./field";
export {
  CopyBlock,
  SettingRow,
  SettingsEmpty,
  SettingsFacts,
  SettingsGroup,
  SettingsItem,
  SettingsList,
  SettingsAccountItem,
  SettingsFieldRow,
  SettingsListRow,
  SettingsMenu,
  SettingsNote,
  SettingsResult,
  SettingsScreen,
  SettingsSection,
  StatusSummary,
  SubmitBar,
  type SettingRowProps,
  type SettingsFactLine,
  type SettingsRowResult,
  type SettingsRowSaid,
} from "./settings";
export {
  ChannelCell,
  ChannelGap,
  ChannelRow,
  ChannelTable,
  type ChannelCellProps,
  type ChannelColumn,
} from "./channels";
export {
  FilterBar,
  FilterFacet,
  FilterToggle,
  RecordTable,
  StateMark,
  type FilterBarProps,
  type FilterFacetProps,
  type FilterValue,
  type RecordAction,
  type RecordColumn,
  type RecordDirection,
  type RecordRow,
  type RecordSort,
  type RecordState,
  type RecordTableProps,
  type RecordTableStates,
} from "./records";
export {
  Pager,
  ShowMore,
  useAddedFocus,
  type AddedFocus,
  type PagerProps,
  type PageTarget,
  type ShowMoreProps,
} from "./pager";
export { NavOrder, navOrderDivider, type NavOrderPlace, type NavOrderProps } from "./nav-order";
export { RestoringPosition, useRestoringPosition, useScrollRestoration, type ScrollMode } from "./scroll";
export {
  ActionScope,
  helpAction,
  LinkAction,
  ShortcutKeys,
  ShortcutProvider,
  useAction,
  useShortcutHelpName,
} from "./shortcuts";
export {
  applyChoices,
  choicesText,
  holderOfKeys,
  parseChoices,
  readKeys,
  typedKeys,
  withChoice,
  type KeyChoices,
  type ScopedKeymap,
} from "./key-choices";
export { RelativeTime, type RelativeTimeProps } from "./time";
export { dateFormat, instantAt, TimeZoneProvider, timeZoneName, useTimeZone, wallTime, type WallTime } from "./zone";
// The app's router reaches the links of the parts through React Aria's RouterProvider, which the app places.
export { I18nProvider, RouterProvider as NavigationProvider, useLocale } from "react-aria-components";
export { NamedGlyph } from "./tooltip";
