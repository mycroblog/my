// SPDX-License-Identifier: AGPL-3.0-only

// The composer's view (#3046's rough, ADR-0155, ADR-0156): from the top, the head (the title, then close at its end),
// the post replied to or quoted (both above the text, as context), the content warning, the text with what the server
// will read in it and the part over the limit marked (the editor of text.tsx, a chunk of its own that comes with this
// one, which layer.tsx loads once the page is idle or the composer first opens), the suggestions for the word at its caret
// (suggest.tsx) and the emoji button at the end of its first line (emoji.tsx), the images as rows with their
// descriptions under which a checkbox marks them sensitive (checked and locked while a content warning has words, which
// marks them too, its hint saying so), or the poll as a card, the form's error (what the server refused of an input it named stands under that
// input, the problem's title alone here), and the row
// that sends it: its tools (images, poll, content warning, the audience and the language as glyphs that open their
// menus, the one menu of the design system), the count, and Post. The audience menu is the article editor's too
// (audience.tsx). A reply to a post whose author approves the reader's replies
// says so in a line over the row. Editing the reader's post, it is titled Edit
// post and saves with Save; what an edit cannot change leaves the row (the poll, the audience), and one muted line over
// the text names the audience and that it stays (a post with a poll is never edited: the server refuses it). A
// redraft is a new post, written from the deleted one. Files dropped on it attach as pasted ones do, and so do the
// files another app shared with a handed post, as it opens; while they are dragged over it, it says that a drop
// attaches them or why it cannot, and files that left some out say so in the form's error. A new post may go out later (ADR-0156): a tool of the row, on
// while a time is set, opens the form of its time within the server's limits, in the reader's zone; while it has one,
// a line over the row says when, and Schedule takes Post's place, which stays alone at the row's end. A menu in the
// head, before close, keeps it as a draft or opens the drafts (drafts.tsx). The language menu marks the reader's
// default and leads to its setting, leaving the composer as by accident. A draft whose scheduled post failed says
// why and what Post does now; a reply whose post is gone is not posted as it is, and its alert offers to make it a new
// post or to delete it, after asking. A save refused for a newer draft saved elsewhere says so and opens that one. A new
// post the server's automated review refused offers its appeal in the error's place (refused.tsx), and one a restriction of
// the reader's account refused leads to Account status, where it is appealed. A post on an event's
// board names the board over the text, and has no audience, time or drafts: the board decides who reads it. Its state
// is the hook's (use-composer.ts). Kept on the screen (`standing`, on-screen.tsx, ADR-0110 §11) it is the same form in
// the frame held at the head of its column: no head, the text a field that takes the caret only where the reader gives
// it, and the drafts' menu the last of the tools, with Discard the post in a group of its own while something is
// written; Escape in what is written discards it too, and with nothing written moves the focus on to the first post
// under the composer.

import { useHookAppeal } from "@my/app-data";
import {
  accountStatusPath,
  displaySettingsPath,
  isRemote,
  PollCard,
  PollOption,
  PollOptions,
  QuoteContext,
  ReplyContext,
  scheduleTime,
  ScheduleTime,
  ScheduleZone,
  sentenceHandleOf,
} from "@my/app-components";
import {
  AttachButton,
  AttachmentList,
  AttachmentRow,
  Button,
  CaptionLine,
  CharCount,
  CheckField,
  ChoiceSelect,
  ComposerFrame,
  ComposerOnScreen,
  ComposerText,
  ConfirmDialog,
  focusUnderComposer,
  FormAlert,
  IconButton,
  MenuButton,
  MenuGroup,
  MenuItem,
  PollSettings,
  TextButton,
  TextLink,
  useLocale,
  useTimeZone,
  WarningField,
  type ComposerFrameProps,
} from "@my/design-system";
import type { EditorHandle } from "@my/design-system/editor";
import { useEffect, useId, useImperativeHandle, useRef, useState, type ReactNode, type Ref } from "react";
import { fieldError } from "../field-errors";
import { stringsIn } from "../locale";
import { formatParts } from "../slots";
import { AudienceTool, visibilityIcon, type AudiencePanel } from "./audience";
import { EditorFailed, PostText, WarningText } from "./editors";
import { ComposerEmoji } from "./emoji";
import { postHeld, RefusedAppeal } from "./refused";
import { useSuggestions } from "./suggest";
import { Language, Schedule } from "./tools";
import {
  boardOf,
  descriptionRequired,
  maxAttachments,
  nearChars,
  newPoll,
  pastedMedia,
  pollDurations,
  pollLimits,
  quotesRemote,
  usedChars,
  visibilities,
  written,
  type PollDraft,
} from "./model";
import type { Composer } from "./use-composer";

type T = ReturnType<typeof stringsIn>["t"];

export { preloadComposerText } from "./editors";

/** How long a poll runs, as its choice reads. */
function durationName(seconds: number, t: T): string {
  if (seconds < 3600) return t("compose.poll.minutes", { count: seconds / 60 });
  if (seconds < 86400) return t("compose.poll.hours", { count: seconds / 3600 });
  return t("compose.poll.days", { count: seconds / 86400 });
}

/** The audience tool of the post: a quote of a remote post says over the visibilities why some cannot be chosen. */
function Audience({
  c,
  t,
  open,
  setOpen,
}: {
  c: Composer;
  t: T;
  open: AudiencePanel | undefined;
  setOpen: (o: AudiencePanel | undefined) => void;
}) {
  const { draft, settings, answered } = c;
  const remote = draft.target.kind === "quote" && !draft.quoteRemoved && answered !== undefined && isRemote(answered);
  return (
    <AudienceTool
      visibility={draft.visibility}
      policy={draft.policy}
      visibilities={visibilities}
      onChange={c.change}
      domain={settings.domain}
      unavailable={remote ? { why: t("compose.quote_remote"), of: (v) => !quotesRemote(v) } : undefined}
      t={t}
      open={open}
      setOpen={setOpen}
    />
  );
}

/** The poll's card: its options headed by their marks, then how long it runs and how it counts. */
function Poll({
  poll,
  t,
  errorOf,
  onChange,
  onRemove,
}: {
  poll: PollDraft;
  t: T;
  /** What the server refused of an option, by its index. */
  errorOf: (i: number) => string | undefined;
  onChange: (p: PollDraft) => void;
  onRemove: () => void;
}) {
  const id = useId();
  return (
    <PollCard title={t("compose.poll")} removeLabel={t("compose.poll.off")} onRemove={onRemove}>
      <PollOptions
        add={
          poll.options.length < pollLimits.max
            ? {
                label: t("compose.poll.add"),
                onPress: () => {
                  onChange({ ...poll, options: [...poll.options, ""] });
                },
              }
            : undefined
        }
      >
        {poll.options.map((option, i) => (
          <PollOption
            key={i}
            value={option}
            label={t("compose.poll.option", { n: i + 1 })}
            multiple={poll.multiple}
            maxLength={pollLimits.length}
            error={errorOf(i)}
            onChange={(value) => {
              onChange({ ...poll, options: poll.options.map((o, j) => (j === i ? value : o)) });
            }}
            remove={
              poll.options.length > pollLimits.min
                ? {
                    label: t("compose.poll.remove_option", { n: i + 1 }),
                    onPress: () => {
                      onChange({ ...poll, options: poll.options.filter((_, j) => j !== i) });
                    },
                  }
                : undefined
            }
          />
        ))}
      </PollOptions>
      <PollSettings>
        <ChoiceSelect
          label={t("compose.poll.duration")}
          icon="time"
          value={t("compose.poll.ends_in", { duration: durationName(poll.duration, t) })}
          items={pollDurations.map((d) => ({
            id: String(d),
            icon: "time" as const,
            label: durationName(d, t),
          }))}
          chosen={String(poll.duration)}
          onChoose={(d) => {
            onChange({ ...poll, duration: Number(d) });
          }}
        />
        <CheckField
          id={`${id}-multiple`}
          name="multiple"
          value="1"
          label={t("compose.poll.multiple")}
          checked={poll.multiple}
          onChange={(multiple) => {
            onChange({ ...poll, multiple });
          }}
        />
        <CheckField
          id={`${id}-hide`}
          name="hide_totals"
          value="1"
          label={t("compose.poll.hide_totals")}
          checked={poll.hideTotals}
          onChange={(hideTotals) => {
            onChange({ ...poll, hideTotals });
          }}
        />
      </PollSettings>
    </PollCard>
  );
}

/** The locale and the time zone a time is said in: the reader's. */
type Reader = { readonly locale: string; readonly timeZone: string | undefined };

/** Why a scheduled post was not posted, in a sentence with the time it was for. */
const failureOf = (failure: NonNullable<Composer["draft"]["failure"]>, reader: Reader, t: T) =>
  t("compose.schedule.failed", {
    time: scheduleTime(failure.publishAt, reader.locale, reader.timeZone),
    reason: t(`compose.schedule.failed.${failure.reason}`),
  });

/**
 * Whether it is a reply whose scheduled post failed for the post it replies to, gone, and not scheduled again: it can
 * be posted only once made a new post, or deleted (#3664).
 */
const orphanOf = (c: Composer) =>
  c.draft.target.kind === "reply" &&
  c.draft.failure?.reason === "reply_unavailable" &&
  c.draft.scheduledAt === undefined &&
  (c.phase.kind === "editing" || c.phase.kind === "posting");

/**
 * The form's error before Post: the first thing that keeps the post from being sent, else how many files the last drop
 * or paste left out (`skipped`).
 */
function alertOf(c: Composer, t: T, reader: Reader, skipped: number): string | undefined {
  if (c.phase.kind === "conflict") return t("compose.conflict");
  if (c.phase.kind === "gone") return t("compose.gone");
  if (c.phase.kind === "failed")
    return c.phase.reason ?? t(c.draft.target.kind === "edit" ? "compose.save_failed" : "compose.failed");
  // A reply whose post is gone: why, alone; what may be done of it follows as actions.
  if (c.draft.failure !== undefined && orphanOf(c))
    return t("compose.orphan", { failure: failureOf(c.draft.failure, reader, t) });
  if (c.draft.failure !== undefined && c.draft.scheduledAt === undefined)
    return t("compose.schedule.failed.next", { failure: failureOf(c.draft.failure, reader, t) });
  if (skipped > 0) return t("compose.drop.skipped", { count: skipped, max: maxAttachments });
  if (!c.checked) return undefined;
  if (c.problems.waiting) return t("compose.wait_uploads");
  if (c.problems.pollInvalid)
    return t("compose.poll.invalid", {
      min: pollLimits.min,
      max: pollLimits.max,
      length: pollLimits.length,
    });
  return undefined;
}

/**
 * `children`, which can wait for the first paint: at once unless `wait`, else once the frame after the mount has painted
 * (a timer from that frame's callback). Their own update draws them alone, not the composer around them, so it is short
 * and comes at once: a transition of the whole composer would wait behind each update of the page meanwhile (the
 * composer's own as it opens), for seconds on a busy device.
 */
function AfterPaint({ wait, children }: { wait: boolean; children: ReactNode }) {
  const [shown, setShown] = useState(!wait);
  useEffect(() => {
    if (shown) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const frame = requestAnimationFrame(() => {
      timer = setTimeout(() => {
        setShown(true);
      }, 0);
    });
    return () => {
      cancelAnimationFrame(frame);
      clearTimeout(timer);
    };
  }, [shown]);
  return shown ? children : null;
}

/** What gives the composer kept on the screen the caret from outside it. */
export type ComposerCaret = {
  /** Gives the text the caret at its end, the page not scrolling. */
  readonly take: () => void;
};

/** How the composer stands where it is kept on the screen. */
export type Standing = {
  /** What gives its text the caret (New post, Undo). */
  readonly caret: Ref<ComposerCaret>;
  /** Hears whether the head of what follows it in the page is in view under it, when that changes. */
  readonly onHeadChange: (atHead: boolean) => void;
};

/**
 * The composer's frame: the dialog over the page, or, kept on the screen (`standing`), the frame held at the head of
 * its column, which has no head: Escape in what is written is `onEscape`.
 */
function ViewFrame({
  standing,
  onEscape,
  ...frame
}: ComposerFrameProps & { standing: Standing | undefined; onEscape: () => void }) {
  if (standing === undefined) return <ComposerFrame {...frame} />;
  return (
    <ComposerOnScreen
      label={frame.title}
      onEscape={onEscape}
      busy={frame.busy}
      note={frame.note}
      alert={frame.alert}
      tools={frame.tools}
      count={frame.count}
      action={frame.action}
      drop={frame.drop}
      onHeadChange={standing.onHeadChange}
    >
      {frame.children}
    </ComposerOnScreen>
  );
}

export type ComposerViewProps = {
  c: Composer;
  /**
   * Close or Escape: the reader means to leave. Kept on the screen: Discard the post, or Escape with something
   * written; the reader means to discard it.
   */
  onClose: () => void;
  /** The backdrop: the reader left by accident. */
  onDismiss: () => void;
  /** Over the page, or in the flow of a page (a story's specimen). */
  layer?: boolean | undefined;
  /** A screen of its own on a phone (the app's choice), or a dialog. */
  phone?: "screen" | "dialog" | undefined;
  /** The emoji picker opens in a sheet (the app's choice on a phone's viewport), else in a popover. */
  pickerSheet?: boolean | undefined;
  /** Opens the list of the reader's drafts and scheduled posts. */
  onDrafts?: (() => void) | undefined;
  /** Keeps what is written as a draft, and closes. */
  onSaveDraft?: (() => void) | undefined;
  /** Opens the newer draft saved elsewhere, in place of this one (a conflict). */
  onNewer?: (() => void) | undefined;
  /** Deletes this draft on the server, once the reader confirmed it, and closes (a reply whose post is gone). */
  onDelete?: (() => void) | undefined;
  /**
   * A specimen opens with this open: the schedule's form, the drafts' menu in the head, the audience menu on one of its
   * panels, the question before a reply whose post is gone is deleted, or files dragged over it (`drop`).
   */
  opened?: "schedule" | "drafts" | "delete" | "drop" | AudiencePanel | undefined;
  /** A specimen shows this as if its chunk could not be fetched: the whole view (the layer's), or its editors. */
  unloaded?: "composer" | "editor" | undefined;
  /** A line its opener hands it, first over the text (ComposeLayer's `note`). */
  note?: string | undefined;
  /** Kept on the screen, in place of the dialog over it. */
  standing?: Standing | undefined;
};

export function ComposerView({
  c,
  onClose,
  onDismiss,
  layer = true,
  phone = "screen",
  pickerSheet = false,
  onDrafts,
  onSaveDraft,
  onNewer,
  onDelete,
  opened,
  unloaded,
  note,
  standing,
}: ComposerViewProps) {
  // Over the page, as the app opens it; kept on the screen it is in the page's flow.
  const over = layer && standing === undefined;
  const { locale } = useLocale();
  const timeZone = useTimeZone();
  const textRef = useRef<EditorHandle>(null);
  const cwRef = useRef<EditorHandle>(null);
  const errorId = useId();
  const cwErrorId = useId();
  const sensitiveId = useId();
  const { t, lang } = stringsIn(locale);
  const [open, setOpen] = useState<AudiencePanel | "language" | "schedule" | undefined>(
    opened === "drafts" || opened === "delete" || opened === "drop" ? undefined : opened,
  );
  const audienceOpen = open === "language" || open === "schedule" ? undefined : open;
  const [draftsOpen, setDraftsOpen] = useState(opened === "drafts");
  // The question before a reply whose post is gone is deleted.
  const [deleting, setDeleting] = useState(opened === "delete");
  // The content warning was added by the writer here: it takes the focus as it mounts (one opened with it does not).
  const [cwFocus, setCwFocus] = useState(false);
  // The text's editor drawn after the composer, as its chunk comes, leaves the focus where the reader has put it
  // meanwhile (the audience's button, which its menu gave the focus back to). It asks as it takes the focus, in its
  // effect: one drawn with the composer, its chunk come while the composer was drawn, runs that effect before this one
  // and before the dialog's, with the focus still on what opened the composer, and is not late.
  const drawn = useRef(false);
  useEffect(() => {
    drawn.current = true;
  }, []);
  const textLate = () => drawn.current;
  // The editors' chunk could not be fetched (or a specimen shows so): said once, in the text's place, Post disabled and
  // the count away until Try again brings them; each try mounts them anew.
  const [editorsFailed, setEditorsFailed] = useState(false);
  const [editorsTry, setEditorsTry] = useState(0);
  const editorsDown = unloaded === "editor" || editorsFailed;
  const failEditors = () => {
    setEditorsFailed(true);
  };
  const { draft, settings, answered, problems } = c;
  const busy = c.phase.kind === "posting";
  // Its draft gone from the server: Post posts what is written as a new post, and says so.
  const gone = c.phase.kind === "gone";
  const editing = draft.target.kind === "edit";
  // A post on an event's board: the board decides who reads it, and it is never a draft nor scheduled.
  const onBoard = boardOf(draft.target) !== undefined;
  const left = settings.maxChars - usedChars(draft);
  // A redraft is a new post, and a post on a board; a quote whose quoted post was taken out is one too.
  const kind = draft.target.kind;
  const title = t(
    `compose.title.${kind === "redraft" || kind === "board" || (kind === "quote" && draft.quoteRemoved) ? "new" : kind}`,
  );
  // How many files the last drop or paste left out (not images, video or audio, or past the limit): said in the form's
  // error until the next files, an attachment removed, or Post.
  const [skipped, setSkipped] = useState(0);
  const alert = alertOf(c, t, { locale, timeZone }, skipped);
  const handle = answered ? sentenceHandleOf((answered.boost ?? answered).account) : "";
  // A reply to a post whose author approves the reader's replies says so over the row, before it is sent.
  const waits = kind === "reply" && (answered?.boost ?? answered)?.permissions?.reply === "pending";
  const tooLong = problems.over > 0;
  // What the server refused of an input it named, beside that input (field-errors.ts).
  const refused = c.phase.kind === "failed" ? c.phase : undefined;
  // The appeal of a post the server's review refused, as the server has it: while it holds the post back, Post waits.
  const appeal = useHookAppeal(refused?.appeal?.decision ?? "", refused?.appeal !== undefined);
  const textError =
    tooLong && !editorsDown ? t("compose.too_long", { max: settings.maxChars }) : fieldError(refused, "text");
  const cwError = fieldError(refused, "cw");
  // A content warning with words marks the images too, as the post is sent (model.ts).
  const warned = (draft.cw?.trim() ?? "") !== "";
  // A reply whose post is gone cannot be posted (the server refuses it) until made a new post: its alert offers that,
  // or Delete…, and stands close under its text, which keeps no room beyond its lines.
  const orphan = orphanOf(c);
  const roomy = draft.attachments.length === 0 && draft.poll === undefined && !orphan;
  // The text completes accounts, hashtags and emoji; the content warning, emoji alone (ADR-0092 §5).
  const textSuggest = useSuggestions({
    field: textRef,
    text: draft.text,
    triggers: ["@", "#", ":"],
    locale,
  });
  const cwSuggest = useSuggestions({ field: cwRef, text: draft.cw ?? "", triggers: [":"], locale });
  const scheduled = draft.scheduledAt;
  // Kept on the screen with nothing written, there is nothing to send: Post waits for the first thing written.
  const idle = standing !== undefined && !written(draft);
  // Post: what the last files left out is no longer said.
  const submit = () => {
    setSkipped(0);
    c.submit();
  };
  // Ctrl+Enter or ⌘+Enter in the text or the content warning does what Post does, while Post can be pressed.
  const send = () => {
    if (!busy && !editorsDown && !orphan && !postHeld(appeal) && !idle) submit();
  };
  // Made a new post: what is written stays, with its content warning, audience and images; the reason goes with the
  // alert, and the text takes the focus, which was on the alert's action.
  const makeNew = () => {
    c.change({ target: { kind: "new" }, failure: undefined });
    textRef.current?.focus();
  };
  // Why it takes no files now, if it does not: while it is sent, with a poll, or at the limit.
  const refusal = busy
    ? t("compose.drop.sending")
    : draft.poll !== undefined
      ? t("compose.drop.poll")
      : draft.attachments.length >= maxAttachments
        ? t("compose.drop.full", { max: maxAttachments })
        : undefined;
  // Files pasted in the text or dropped on the composer attach as the attach button's do, while it takes them; the
  // ones left out (not media, or past the limit) are counted, and said.
  const attach = (files: File[]) => {
    if (refusal !== undefined) return;
    const media = pastedMedia(files);
    const added = Math.min(media.length, maxAttachments - draft.attachments.length);
    setSkipped(files.length - added);
    if (added > 0) c.addFiles(media);
  };
  const addFiles = (files: File[]) => {
    setSkipped(0);
    c.addFiles(files);
  };
  // The files it was handed with (shared from another app) attach once as it opens, as dropped ones do; the draft lets
  // them go, so that opening it again does not attach them twice.
  const handed = useRef(draft.handedFiles);
  useEffect(() => {
    const files = handed.current;
    handed.current = undefined;
    if (files === undefined) return;
    c.change({ handedFiles: undefined });
    attach([...files]);
  }, []);
  const setSchedule = (o: boolean) => {
    setOpen(o ? "schedule" : undefined);
  };
  // The drafts, a place apart from sending this post, in the head: keep this one as a draft, or open the list. An edit
  // is no draft: it is saved at once, and never scheduled; nor is a post on a board.
  // Kept on the screen it is the last of the tools, and while something is written it discards it too, where there is
  // no Escape (a touch tablet); not while what is written is sent.
  const draftsMenu = !editing && !onBoard && (
    <MenuButton
      icon="drafts"
      label={t("compose.later")}
      align={standing === undefined ? "end" : "start"}
      open={draftsOpen}
      onOpenChange={setDraftsOpen}
    >
      <MenuGroup>
        <MenuItem id="save" icon="saveDraft" onAction={onSaveDraft}>
          {t("compose.drafts.save")}
        </MenuItem>
        <MenuItem id="drafts" icon="drafts" onAction={onDrafts}>
          {t("compose.drafts.open")}
        </MenuItem>
      </MenuGroup>
      {standing !== undefined && written(draft) && (
        <MenuGroup>
          <MenuItem
            id="discard"
            icon="delete"
            onAction={() => {
              if (!busy) onClose();
            }}
          >
            {t("compose.discard")}
          </MenuItem>
        </MenuGroup>
      )}
    </MenuButton>
  );
  // New post and Undo give the text the caret at its end; what is written scrolls to it inside the composer.
  const textLength = draft.text.length;
  useImperativeHandle(
    standing?.caret,
    () => ({
      take: () => {
        textRef.current?.write(textLength, textLength, "");
      },
    }),
    [textLength],
  );
  return (
    <>
      <ViewFrame
        standing={standing}
        // With something written Escape discards it; with nothing written it is the way past the composer, to the
        // first post under it.
        onEscape={() => {
          if (written(draft)) onClose();
          else focusUnderComposer(document);
        }}
        title={title}
        closeLabel={t("compose.close")}
        onClose={onClose}
        onDismiss={onDismiss}
        busy={busy}
        layer={layer}
        phone={phone}
        headEnd={(standing === undefined && draftsMenu) || undefined}
        drop={{
          label: refusal ?? t("compose.drop"),
          takes: refusal === undefined,
          onFiles: attach,
          over: opened === "drop",
        }}
        note={
          waits || scheduled !== undefined ? (
            <>
              {waits && (
                <CaptionLine icon="time" lang={lang}>
                  {t("compose.reply_waits", { handle })}
                </CaptionLine>
              )}
              {scheduled !== undefined && (
                <CaptionLine
                  icon="schedule"
                  lang={lang}
                  end={
                    <TextButton
                      onPress={() => {
                        setSchedule(true);
                      }}
                    >
                      {t("compose.schedule.change")}
                    </TextButton>
                  }
                >
                  {/* The zone is stated once on the screen: by the form while it is open, else here. */}
                  {open === "schedule"
                    ? formatParts(t, "compose.schedule.at", {}, { time: <ScheduleTime date={scheduled} /> })
                    : formatParts(
                        t,
                        "compose.schedule.at_zone",
                        {},
                        { time: <ScheduleTime date={scheduled} />, zone: <ScheduleZone /> },
                      )}
                </CaptionLine>
              )}
            </>
          ) : undefined
        }
        alert={
          alert === undefined ? undefined : refused?.appeal !== undefined ? (
            // A post the server's review refused: its alert offers the appeal, then says where the appeal stands.
            <RefusedAppeal refusal={refused.appeal} appeal={appeal} text={draft.text} />
          ) : (
            <FormAlert
              // A draft gone is told in the text's weight: Post, right after it, posts what is written as a new post.
              regular={gone}
              // A reply whose post is gone is a state it opens in, not news.
              announce={!orphan}
              action={
                c.phase.kind === "conflict" ? (
                  <TextButton onPress={() => onNewer?.()}>{t("compose.conflict.open")}</TextButton>
                ) : orphan ? (
                  // Its only ways out, each pressed over Post's height.
                  <>
                    <TextButton tall isDisabled={busy} onPress={makeNew}>
                      {t("compose.orphan.new")}
                    </TextButton>
                    {" · "}
                    <TextButton
                      tall
                      isDisabled={busy}
                      onPress={() => {
                        setDeleting(true);
                      }}
                    >
                      {t("compose.drafts.delete")}
                    </TextButton>
                  </>
                ) : refused?.restricted ? (
                  // A post a restriction of the account refused: its alert leads to Account status, where the reader
                  // sees why and appeals; the composer is left as by accident, which keeps what was written.
                  <TextLink href={accountStatusPath} onPress={onDismiss}>
                    {t("settings.account.status")}
                  </TextLink>
                ) : undefined
              }
            >
              {alert}
            </FormAlert>
          )
        }
        tools={
          // Over the page, the press that opens it draws the frame and the text, focused, alone; the tools come once
          // that has painted, their row as tall meanwhile.
          <AfterPaint wait={over}>
            <AttachButton
              label={t("compose.attach")}
              accept="image/*,video/*,audio/*"
              isDisabled={draft.poll !== undefined || draft.attachments.length >= maxAttachments}
              onFiles={addFiles}
            />
            {!editing && (
              <IconButton
                icon="poll"
                label={t(draft.poll ? "compose.poll.off" : "compose.poll.on")}
                pressed={draft.poll !== undefined}
                isDisabled={draft.attachments.length > 0}
                onPress={() => {
                  c.change({ poll: draft.poll ? undefined : newPoll });
                }}
              />
            )}
            <IconButton
              icon="hidden"
              label={t(draft.cw === undefined ? "compose.cw.on" : "compose.cw.off")}
              pressed={draft.cw !== undefined}
              onPress={() => {
                // The field added takes the focus, to be written at once; taken out, the focus goes back to the text.
                const adding = draft.cw === undefined;
                setCwFocus(adding);
                c.change({ cw: adding ? "" : undefined });
                if (!adding) textRef.current?.focus();
              }}
            />
            {!editing && !onBoard && <Audience c={c} t={t} open={audienceOpen} setOpen={setOpen} />}
            {!editing && !onBoard && (
              <Schedule
                at={c.draft.scheduledAt}
                limits={settings.schedule}
                onSet={(scheduledAt) => {
                  c.change({ scheduledAt });
                }}
                t={t}
                locale={locale}
                open={open === "schedule"}
                setOpen={setSchedule}
                trigger={
                  <IconButton
                    icon="schedule"
                    label={t(scheduled === undefined ? "compose.schedule.tool" : "compose.schedule.tool_set")}
                    pressed={scheduled !== undefined}
                  />
                }
              />
            )}
            <Language
              current={draft.language}
              preferred={settings.language}
              onChoose={(language) => {
                c.change({ language });
              }}
              t={t}
              lang={lang}
              open={open === "language"}
              setOpen={(o) => {
                setOpen(o ? "language" : undefined);
              }}
              // The setting of the language posts start from: the composer is left as by accident, nothing lost.
              settings={{ href: displaySettingsPath, onFollow: onDismiss }}
            />
            {standing !== undefined && draftsMenu}
          </AfterPaint>
        }
        count={
          editorsDown ? undefined : (
            <CharCount
              left={left}
              near={nearChars}
              label={left < 0 ? t("compose.over", { count: -left }) : t("compose.remaining", { count: left })}
            />
          )
        }
        action={
          <Button
            kind="primary"
            size="timeline"
            busy={busy}
            isDisabled={editorsDown || orphan || postHeld(appeal) || idle}
            onPress={submit}
          >
            {t(
              editing
                ? "compose.save"
                : gone
                  ? "compose.gone.post"
                  : scheduled === undefined
                    ? "compose.post"
                    : "compose.schedule.post",
            )}
          </Button>
        }
      >
        {note !== undefined && (
          <CaptionLine icon="caution" alert>
            {note}
          </CaptionLine>
        )}
        {editing && (
          <CaptionLine icon={visibilityIcon[draft.visibility]} lang={lang}>
            {t("compose.edit.fixed", { visibility: t(`compose.visibility.${draft.visibility}`) })}
          </CaptionLine>
        )}
        {draft.target.kind === "board" && (
          <CaptionLine icon="board" lang={lang}>
            {t("compose.on_board", { title: draft.target.title || t("notifications.untitled_event") })}
          </CaptionLine>
        )}
        {draft.target.kind === "reply" && answered && !orphan && (
          <ReplyContext status={answered} note={t("compose.replying_to", { handle })} />
        )}
        {draft.target.kind === "quote" && !draft.quoteRemoved && answered && (
          <QuoteContext
            status={answered}
            removeLabel={t("compose.quote.remove")}
            onRemove={() => {
              c.change({ quoteRemoved: true });
            }}
          />
        )}
        {draft.cw !== undefined && (
          <WarningField error={cwError} errorId={cwErrorId}>
            {!editorsDown && (
              <WarningText
                key={editorsTry}
                onFailed={failEditors}
                value={draft.cw}
                label={t("compose.cw.label")}
                placeholder={t("compose.cw.placeholder")}
                invalid={cwError !== undefined}
                describedBy={cwError === undefined ? undefined : cwErrorId}
                handle={cwRef}
                autoFocus={cwFocus}
                suggest={cwSuggest.suggest}
                {...cwSuggest.caret}
                readOnly={busy}
                onSubmit={send}
                onChange={(cw) => {
                  c.change({ cw });
                }}
              />
            )}
          </WarningField>
        )}
        <ComposerText
          error={textError}
          errorId={errorId}
          roomy={roomy}
          field={standing !== undefined}
          end={editorsDown ? undefined : <ComposerEmoji text={textRef} sheet={pickerSheet} disabled={busy} />}
        >
          {editorsDown ? (
            <EditorFailed
              t={t}
              onLoaded={() => {
                setEditorsFailed(false);
                setEditorsTry((n) => n + 1);
              }}
            />
          ) : (
            <PostText
              key={editorsTry}
              onFailed={failEditors}
              value={draft.text}
              label={t("compose.text.label")}
              placeholder={t("compose.text.placeholder")}
              over={problems.over}
              describedBy={textError === undefined ? undefined : errorId}
              invalid={textError !== undefined}
              readOnly={busy}
              roomy={roomy}
              field={standing !== undefined}
              autoFocus={over}
              late={textLate}
              ended
              handle={textRef}
              suggest={textSuggest.suggest}
              {...textSuggest.caret}
              onSubmit={send}
              onFiles={attach}
              onChange={(value) => {
                c.change({ text: value });
              }}
            />
          )}
        </ComposerText>
        {draft.attachments.length > 0 && (
          <AttachmentList>
            {draft.attachments.map((a) => (
              <AttachmentRow
                key={a.key}
                src={a.preview}
                state={a.state}
                status={t(
                  a.state === "uploading"
                    ? "compose.uploading"
                    : a.state === "processing"
                      ? "compose.processing"
                      : a.id === undefined
                        ? "compose.upload_failed"
                        : "compose.media_failed",
                )}
                retry={
                  a.state === "failed" && (a.file !== undefined || a.id !== undefined)
                    ? {
                        label: t("compose.retry"),
                        onPress: () => {
                          c.retry(a.key);
                        },
                      }
                    : undefined
                }
                description={a.description}
                onDescription={(value) => {
                  c.describe(a.key, value);
                }}
                descriptionLabel={t("compose.description")}
                placeholder={t("compose.description.hint")}
                missing={
                  a.description.trim() === ""
                    ? settings.requireDescriptions && c.checked
                      ? { text: t(descriptionRequired(settings)), required: true }
                      : { text: t("compose.description.missing"), required: false }
                    : undefined
                }
                error={fieldError(refused, `media:${a.key}`)}
                removeLabel={t("compose.remove")}
                onRemove={() => {
                  setSkipped(0);
                  c.remove(a.key);
                }}
              />
            ))}
          </AttachmentList>
        )}
        {draft.attachments.length > 0 && (
          <CheckField
            id={sensitiveId}
            name="sensitive"
            value="1"
            label={t("compose.sensitive")}
            checked={draft.sensitive === true || warned}
            disabled={warned || busy}
            hint={warned ? t("compose.sensitive.warned") : undefined}
            onChange={(sensitive) => {
              c.change({ sensitive });
            }}
          />
        )}
        {draft.poll && (
          <Poll
            poll={draft.poll}
            t={t}
            errorOf={(i) => fieldError(refused, `option:${String(i)}`)}
            onChange={(poll) => {
              c.change({ poll });
            }}
            onRemove={() => {
              c.change({ poll: undefined });
            }}
          />
        )}
      </ViewFrame>
      {deleting && (
        // Delete… asks first, in the drafts' list's words; Cancel goes back to the draft.
        <ConfirmDialog
          title={t("compose.drafts.delete.title")}
          cancel={t("compose.drafts.delete.cancel")}
          confirm={t("compose.drafts.delete.confirm")}
          layer={layer}
          onCancel={() => {
            setDeleting(false);
          }}
          onConfirm={() => {
            setDeleting(false);
            onDelete?.();
          }}
        >
          {t("compose.drafts.delete.text")}
        </ConfirmDialog>
      )}
    </>
  );
}
