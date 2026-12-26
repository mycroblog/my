// SPDX-License-Identifier: AGPL-3.0-only

// The composer over the screen, and how it is left (#3046's decisions, ADR-0156): the app opens it for a target (a new
// post, a reply, a quote, an edit of the reader's post, a redraft), for a post handed from outside, or for a draft of
// the reader's on the server, and closes it when asked; this decides what leaving does.
//
// - Post: the post goes into the home timeline at once (app-data), and the composer closes.
// - Save (an edit): every copy of the post shows the edit (app-data), the composer closes, and a notice says so. An
//   edit closed goes without a word; left by accident it is kept on this page alone, never as a server draft.
// - Schedule, or Save as draft: the post is kept on the server, scheduled if it has a time, and the composer closes.
// - Close or Escape with a written post: the post is discarded, and a notice offers Undo for a moment, which opens the
//   composer again with the post. Nothing is asked: Escape is often pressed by mistake around an input method.
// - Close or Escape on a draft opened from the server: changed, it closes at once and its changes are saved to that
//   draft, and a notice says so for the same moment, with Open the draft, which opens it again; a save that got no
//   answer says so, with Try again, the changes kept on this page meanwhile; a save refused for a newer draft saved
//   elsewhere says so, with Open the newer one, as the composer does (§9); one gone since is saved as a new draft.
//   Nothing is asked here either. Unchanged, it closes without a word, the draft as it was.
// - Delete… (a reply whose post is gone), once confirmed: its draft is deleted on the server, and the composer closes;
//   a delete that fails says so in a notice, with Try again.
// - Leaving by accident (the backdrop, or the app closing it without a word): the
//   post is saved as a draft on the server, without a word, and kept here, so that opening the composer for the same
//   target (New post, or Reply or Quote on the same post) brings it back. A post on an event's board is kept here
//   alone: a draft of the server's would leave the board.
// - A post handed from outside (the share page) opens with what it was handed, over a draft kept for its target, and
//   its opener hears how it was left: posted, kept on the server, or closed unsent. Closed, or left by accident, it is
//   kept on this page alone, without a word, and opening its target again without what it was handed brings it back.
// - While a post or a save is in flight, none of these leaves it, nor do the drafts open; a composer the app closed
//   then hears nothing of its answer.
//
// - The composer kept on the screen (on-screen.tsx, ADR-0110 §11) is no composer of the layer's, but what leaves it
//   leaves as from here (standing.ts): a post discarded there has this notice and Undo, which puts it back there, or
//   opens the composer with it once the reader is elsewhere; one posted from further down the timeline, out of sight,
//   has a notice with Show the post, which goes to the timeline's head, for the same moment or until the reader is
//   there; and its drafts' menu opens the drafts here, over the screen, with no post to go back to. A new post left
//   here by accident is in it at once, where it stands with nothing written. While the post it sent is still on its
//   way after it went, the composer of a new post opens here with that post, being sent, hears its answer, and closes
//   once it went out.
//
// The composer's head opens the reader's drafts and scheduled posts in its place (drafts.tsx), which goes back to the
// post being written, as it was, by Back or by its close, which gives the focus back to the head's menu that opened it
// (with no post to go back to, its close closes the layer); a delete or a taking back that fails says so there, with
// Try again. Or it opens one of them in the composer, read again from the server with its images, so that it
// goes on from any device; the post being written is then left as by accident. A save refused for a newer draft saved
// elsewhere opens the newer one in place of what was written (§9). A draft of an article opens in the article editor,
// which the app places, and the layer closes.

import {
  useComposeSettings,
  useComposeWrites,
  useDrafts,
  type ComposeSettings,
  type ComposeWrites,
  type Status,
} from "@my/app-data";
import {
  ComposerFrame,
  ComposerOnScreenRoom,
  ModalPresence,
  Placeholder,
  showNewest,
  UndoNotice,
  useLocale,
  whenIdle,
} from "@my/design-system";
import { Suspense, useEffect, useRef, useState } from "react";
import { stringsIn } from "../locale";
import { ChunkBoundary, retryingLazy } from "./chunk";
import type { ComposerViewProps } from "./composer";
import { DraftsView, useDraftWrites } from "./drafts";
import {
  changed,
  emptyDraft,
  filledDraft,
  fromServer,
  targetKey,
  written,
  type Draft,
  type Left,
  type Opening,
} from "./model";
import { flying, kept, serveStanding, showFlight, standingComposer, type LayerService } from "./standing";
import { useComposer, type Phase } from "./use-composer";

/**
 * How long the notice of a discarded post offers Undo, that of a closed draft's save says how it went, and that of a
 * post sent out of sight offers to show it.
 */
const undoMs = 6000;

/**
 * The composer's view, a chunk of its own apart from the entry, fetched once (each call after the first gets the same
 * promise, but after a failed fetch, which the next tries again), with its editor; and the module, once here.
 */
let loading: Promise<typeof import("./composer")> | undefined;
let loaded: typeof import("./composer") | undefined;
const loadView = () =>
  (loading ??= import("./composer").then(
    (m) => {
      loaded = m;
      m.preloadComposerText();
      return m;
    },
    (error: unknown) => {
      loading = undefined;
      throw error;
    },
  ));

/** Fetches the composer's view and its editor ahead of its first opening. */
function preloadComposer(): void {
  // A failed fetch is tried again by the next.
  loadView().catch(() => undefined);
}

const lazyComposerView = retryingLazy(() => loadView().then((m) => m.ComposerView));

/** The view chosen once, as it mounts: drawn at once where its module came already, else as it comes. */
function ChosenView(props: ComposerViewProps) {
  const [View] = useState(() => loaded?.ComposerView ?? lazyComposerView.get());
  return (
    // Kept on the screen, its room is held while it comes, so that what follows it does not move when it does.
    <Suspense fallback={props.standing === undefined ? null : <ComposerOnScreenRoom />}>
      <View {...props} />
    </Suspense>
  );
}

/**
 * In the view's place when its chunk could not be fetched: the composer's frame, as tall as what it holds, that it
 * could not be loaded, in the placeholder slot under its title, with the slot's Try again (busy while it runs).
 */
function ViewFailed({
  c,
  layer,
  phone,
  onClose,
  onDismiss,
  standing,
  retry,
  retrying,
}: ComposerViewProps & { retry: () => void; retrying: boolean }) {
  const { t } = stringsIn(useLocale().locale);
  const kind = c.draft.target.kind;
  const failed = (
    <Placeholder place="section" state="failed" text={t("compose.load_failed")} onRetry={retry} retrying={retrying} />
  );
  // Kept on the screen it has no frame of its own: the placeholder stands in the screen, where the composer would.
  if (standing !== undefined) return failed;
  return (
    <ComposerFrame
      title={t(`compose.title.${kind === "redraft" || kind === "board" ? "new" : kind}`)}
      closeLabel={t("compose.close")}
      onClose={onClose}
      onDismiss={onDismiss}
      layer={layer}
      phone={phone}
      fit
    >
      {failed}
    </ComposerFrame>
  );
}

/**
 * The composer's view: drawn at once where its module came already, so that its text takes the focus inside the press
 * that opened it (a phone opens its keyboard only then), else as it comes; one that could not be fetched says so.
 */
export function ComposerView(props: ComposerViewProps) {
  if (props.unloaded === "composer") return <ViewFailed {...props} retry={() => undefined} retrying={false} />;
  return (
    <ChunkBoundary
      fallback={(retry, retrying) => <ViewFailed {...props} retry={retry} retrying={retrying} />}
      onRetry={lazyComposerView.retry}
      load={loadView}
    >
      <ChosenView {...props} />
    </ChunkBoundary>
  );
}

/** The drafts read from the server, as they were read or last saved, by their key: what a closed one changed of them. */
const asRead = new Map<string, Draft>();

/**
 * Reads the reader's draft of `id` from the server, with its images, as the composer's draft; the draft of an article,
 * which the article editor writes, is `"article"`.
 */
async function load(id: string, writes: ComposeWrites, settings: ComposeSettings): Promise<Draft | "article"> {
  const { draft, saved } = await writes.readDraft(id);
  if (draft.article !== undefined) return "article";
  const media = await Promise.all(draft.media.map((m) => writes.media(m.id).catch(() => undefined)));
  const d = fromServer(draft, saved, media, settings, crypto.randomUUID());
  asRead.set(d.key, d);
  return d;
}

/** How the composer was left. */
type Leaving = "posted" | "kept" | "close" | "dismiss" | "deleted";

/** What a handed post's opener hears of each way of leaving. */
const leftBy: Readonly<Record<Leaving, Left>> = {
  posted: "posted",
  kept: "kept",
  close: "closed",
  dismiss: "closed",
  deleted: "closed",
};

function Open({
  initial,
  layer,
  phone,
  pickerSheet,
  track,
  onLeave,
  onLanded,
  onDrafts,
  onNewer,
  phase,
  opened,
  unloaded,
  note,
}: {
  initial: Draft;
  layer: boolean;
  phone: "screen" | "dialog";
  pickerSheet: boolean;
  track: (d: Draft) => void;
  onLeave: (how: Leaving, d: Draft, status?: Status) => void;
  /** The page's post on its way, which it opened with, went out: the page let it go. */
  onLanded: () => void;
  onDrafts: (d: Draft) => void;
  onNewer: (d: Draft) => void;
  phase: Phase | undefined;
  opened: ComposerViewProps["opened"];
  unloaded: ComposerViewProps["unloaded"];
  note: string | undefined;
}) {
  const c = useComposer(
    initial,
    {
      onPosted: (status, draft) => {
        onLeave("posted", draft, status);
      },
      onKept: (draft) => {
        onLeave("kept", draft);
      },
    },
    phase,
  );
  useEffect(() => {
    track(c.draft);
  });
  // The page's post on its way, which it opened with, being sent: its answer comes here.
  const live = useRef({ c, onLanded });
  useEffect(() => {
    live.current = { c, onLanded };
  });
  useEffect(
    () =>
      showFlight(initial, (answer, draft) => {
        if (answer.kind === "refused") live.current.c.refuse(draft, answer.error);
        else live.current.onLanded();
      }),
    [initial],
  );
  // A draft read from the server and filled in by the post it answers as it opened (a reply's mentions): what a close
  // compares with is the draft filled in, which the reader did not change.
  useEffect(() => {
    if (c.from !== initial && asRead.get(initial.key) === initial) asRead.set(initial.key, c.from);
  }, [c.from, initial]);
  return (
    <ComposerView
      c={c}
      layer={layer}
      phone={phone}
      pickerSheet={pickerSheet}
      opened={opened}
      unloaded={unloaded}
      note={note}
      onClose={() => {
        onLeave("close", c.draft);
      }}
      onDismiss={() => {
        onLeave("dismiss", c.draft);
      }}
      onSaveDraft={c.keep}
      onDrafts={() => {
        // Not while what was written is being sent: it would be left with its answer unheard.
        if (c.phase.kind !== "posting") onDrafts(c.draft);
      }}
      onNewer={() => {
        onNewer(c.draft);
      }}
      onDelete={() => {
        onLeave("deleted", c.draft);
      }}
    />
  );
}

/** The reader's drafts and scheduled posts in the composer's place, as the server lists them. */
function Drafts({
  layer,
  phone,
  onBack,
  onClose,
  onDismiss,
  onOpen,
}: {
  layer: boolean;
  phone: "screen" | "dialog";
  onBack: () => void;
  onClose: () => void;
  onDismiss: () => void;
  onOpen: (id: string, schedule: boolean) => void;
}) {
  const drafts = useDrafts();
  const writes = useDraftWrites(drafts);
  const state = drafts.lists
    ? { kind: "ready" as const, ...drafts.lists }
    : drafts.failed
      ? { kind: "failed" as const, retrying: drafts.retrying }
      : { kind: "loading" as const };
  return (
    <DraftsView
      state={state}
      layer={layer}
      phone={phone}
      onBack={onBack}
      onClose={onClose}
      onDismiss={onDismiss}
      onRetry={drafts.retry}
      onOpen={(id, schedule = false) => {
        onOpen(id, schedule);
      }}
      onUnschedule={writes.onUnschedule}
      onDelete={writes.onDelete}
      failure={writes.failure}
    />
  );
}

export type ComposeLayerProps = {
  /** What the composer is open for; none while it is closed. */
  target: Opening | undefined;
  /** Opens the composer for a target (Undo). */
  onOpen: (target: Opening) => void;
  /** Closes it, once it was left. */
  onClose: () => void;
  /** A screen of its own on a phone, or a dialog: the app's choice by the viewport. */
  phone?: "screen" | "dialog" | undefined;
  /** The emoji picker opens in a sheet: the app's choice on a phone's viewport; else in a popover. */
  pickerSheet?: boolean | undefined;
  /** In the flow of a page instead of over it (a story's specimen). */
  inline?: boolean | undefined;
  /** The draft it opens with, in place of the one kept or an empty one (a story's specimen). */
  initial?: Draft | undefined;
  /** What a story's specimen opens in: its phase, and what is open in it. */
  specimen?: ComposeSpecimen | undefined;
  /** Opens the reader's draft of an article of `id` in the article editor, which the app places; the layer closes. */
  onOpenArticle?: ((id: string) => void) | undefined;
  /**
   * A line its opener hands it, over the text, while it is open: what the opener could not do of what it was asked
   * (the share page's post to reply to or quote, not found).
   */
  note?: string | undefined;
};

/** A story's specimen of the composer: the phase it opens in, what is open in it, and what could not be loaded. */
export type ComposeSpecimen = {
  readonly phase?: Phase | undefined;
  readonly opened?: ComposerViewProps["opened"];
  readonly unloaded?: ComposerViewProps["unloaded"];
};

/**
 * What the layer shows in place of the target's composer: a draft in the composer (`id` tells one opening from the
 * next), or the drafts, with the post that was being written to go
 * back to.
 */
type Screen =
  { kind: "compose"; draft: Draft; id: string; schedule: boolean } | { kind: "drafts"; back: Draft | undefined };

/**
 * The notice of a draft opened from the server and closed with changes: saved to it (`id`), not saved for want of an
 * answer (`draft`, to save again), or refused for a newer one saved elsewhere (`id`, the newer one's).
 */
type DraftNotice = { kind: "saved"; id: string } | { kind: "unsaved"; draft: Draft } | { kind: "conflict"; id: string };

/** The composer for `target`, over the screen, and the notice of a post discarded from it. */
export function ComposeLayer({
  target,
  onOpen,
  onClose,
  phone = "screen",
  pickerSheet = false,
  inline = false,
  initial,
  specimen = {},
  onOpenArticle,
  note,
}: ComposeLayerProps) {
  const { t } = stringsIn(useLocale().locale);
  const settings = useComposeSettings();
  const writes = useComposeWrites();
  const [discarded, setDiscarded] = useState<Draft | undefined>(undefined);
  const [saved, setSaved] = useState(false);
  // A draft whose delete failed: it stays on the server, and the notice offers to delete it again.
  const [undeleted, setUndeleted] = useState<Draft | undefined>(undefined);
  // How the save of a draft closed with changes went.
  const [draftNotice, setDraftNotice] = useState<DraftNotice | undefined>(undefined);
  // A post went from the composer kept on the screen out of sight: said for a moment, or until told otherwise.
  const [posted, setPosted] = useState<"passing" | "staying" | undefined>(undefined);
  // How its action shows that post, where it is not at the timeline's head.
  const showPosted = useRef<(() => void) | undefined>(undefined);
  // The drafts and scheduled posts, opened from the composer kept on the screen: over the screen, with no target.
  const [listing, setListing] = useState(false);
  // What shows in place of the target's composer, for the target it was opened over.
  const [screens, setScreens] = useState<{ key: string; screen: Screen } | undefined>(undefined);
  // The draft of the composer shown, as it was last drawn, by its target's key.
  const latest = useRef<{ key: string; draft: Draft } | undefined>(undefined);
  const left = useRef(false);
  const key = target && targetKey(target);
  const screen = screens !== undefined && screens.key === key ? screens.screen : undefined;
  const show = (s: Screen) => {
    if (key !== undefined) setScreens({ key, screen: s });
  };
  /** Closes the layer; what showed in place of the composer goes with it, so the next opening starts at the composer. */
  const close = () => {
    setScreens(undefined);
    onClose();
  };

  // The composer's view and its editor come once the page is idle, so that it opens with its text ready to write.
  useEffect(() => whenIdle(preloadComposer), []);

  // A new target opens a new composer; the one before was left already, or is left by accident now (the app closed it
  // without a word).
  const shown = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (shown.current === key) return;
    const before = latest.current;
    // The page's post on its way, shown there, goes on as it did.
    const onWay = before !== undefined && flying()?.key === before.draft.key;
    if (!left.current && before && before.key === shown.current && written(before.draft) && !onWay) {
      void kept.keep(before.draft, writes, settings);
      standingComposer()?.offer();
    }
    shown.current = key;
    left.current = false;
  });

  // A draft the app opens (a notification of its failed schedule) is read from the server, with the session's writes
  // and settings, once per opening; one that cannot be read (deleted since) leaves the reader at the list.
  const session = useRef({ writes, settings, onOpenArticle, onClose });
  useEffect(() => {
    session.current = { writes, settings, onOpenArticle, onClose };
  });
  const draftId = target?.kind === "draft" ? target.id : undefined;
  const draftSchedule = target?.kind === "draft" && target.schedule === true;
  useEffect(() => {
    if (draftId === undefined || key === undefined) return undefined;
    const closed = new AbortController();
    load(draftId, session.current.writes, session.current.settings).then(
      (draft) => {
        if (closed.signal.aborted) return;
        // The draft of an article opens in the article editor, in the layer's place.
        if (draft === "article") {
          setScreens(undefined);
          session.current.onClose();
          session.current.onOpenArticle?.(draftId);
          return;
        }
        setScreens({ key, screen: { kind: "compose", draft, id: draft.key, schedule: draftSchedule } });
      },
      () => {
        if (!closed.signal.aborted) setScreens({ key, screen: { kind: "drafts", back: undefined } });
      },
    );
    return () => {
      closed.abort();
    };
  }, [draftId, key, draftSchedule]);

  useEffect(() => {
    const none =
      discarded === undefined && !saved && undeleted === undefined && draftNotice === undefined && posted !== "passing";
    if (none || inline) return undefined;
    const timer = setTimeout(() => {
      setDiscarded(undefined);
      setSaved(false);
      setUndeleted(undefined);
      setDraftNotice(undefined);
      setPosted((p) => (p === "passing" ? undefined : p));
    }, undoMs);
    return () => {
      clearTimeout(timer);
    };
  }, [discarded, saved, undeleted, draftNotice, posted, inline]);

  /** Deletes the reader's draft `d`, here and on the server; a failure says so, with Try again. */
  const deleteDraft = (d: Draft) => {
    setUndeleted(undefined);
    void kept.remove(d, writes).then((deleted) => {
      if (!deleted) {
        setDiscarded(undefined);
        setSaved(false);
        setDraftNotice(undefined);
        setPosted(undefined);
        setUndeleted(d);
      }
    });
  };

  /**
   * Saves the changes of `d`, a draft opened from the server and closed, to that draft once the composer closed; a
   * notice says how it went. Saved, the page lets it go; not saved, the page keeps it.
   */
  const saveClosed = (d: Draft) => {
    setDraftNotice(undefined);
    void kept.keep(d, writes, settings, { onConflict: "refuse" }).then((result) => {
      let notice: DraftNotice | undefined;
      if (result.kind === "saved") {
        asRead.set(d.key, d);
        const key = targetKey(d.target);
        if (kept.get(key)?.key === d.key) kept.delete(key);
        notice = { kind: "saved", id: result.saved.id };
      } else if (result.kind === "failed") notice = { kind: "unsaved", draft: d };
      else if (result.kind === "conflict" && d.saved !== undefined) notice = { kind: "conflict", id: d.saved.id };
      if (notice === undefined) return;
      setDiscarded(undefined);
      setSaved(false);
      setUndeleted(undefined);
      setPosted(undefined);
      setDraftNotice(notice);
    });
  };

  /**
   * What becomes of `d` as it leaves a composer by `how`, here, on the server and in the notices; `handed`, it was
   * handed from outside and is no draft of the server's.
   */
  const part = (how: Leaving, d: Draft, handed: boolean) => {
    const editing = d.target.kind === "edit";
    if (how === "posted" || how === "kept") {
      kept.settle(d, writes);
      if (editing) {
        setDiscarded(undefined);
        setSaved(true);
      }
    } else if (how === "deleted") {
      // Deleted after asking: here, and on the server once what was being saved of it is saved.
      deleteDraft(d);
    } else if (editing) {
      // An edit is no post of its own: left by accident it is kept here alone, and closed it goes without a word, the
      // post as it was.
      if (how === "dismiss") kept.set(targetKey(d.target), d);
      else kept.delete(targetKey(d.target));
    } else if (handed && d.stored !== true) {
      // A handed post closed or left by accident is kept on this page alone, without a word, for its opener to open
      // again (its target without a fill): never a server draft, nor a discard with Undo.
      kept.set(targetKey(d.target), d);
    } else if (how === "dismiss") {
      if (written(d)) void kept.keep(d, writes, settings);
    } else if (d.stored === true) {
      // A draft opened from the server, closed: its changes are saved to it once the composer closed; unchanged, it
      // stays as it was. One brought back from this page (left by accident before) is saved again.
      const from = asRead.get(d.key);
      if (from !== undefined && !changed(d, from, settings)) kept.delete(targetKey(d.target));
      else saveClosed(d);
    } else {
      kept.forget(d, writes);
      if (written(d)) {
        setPosted(undefined);
        setDiscarded({ ...d, saved: undefined });
      }
    }
  };

  const leave = (how: Leaving, d: Draft) => {
    left.current = true;
    const handed = target?.kind === "handed" ? target : undefined;
    part(how, d, handed !== undefined);
    close();
    handed?.onLeft?.(leftBy[how]);
    // A new post the page keeps of it is in the composer kept on the screen at once, where that holds nothing.
    if (how === "dismiss") standingComposer()?.offer();
  };

  // What the composer kept on the screen has the layer do, while the layer is there.
  const service = useRef<LayerService | undefined>(undefined);
  useEffect(() => {
    service.current = {
      closed: (d) => {
        part("close", d, false);
      },
      sent: (outOfSight, stays = false, showPost) => {
        showPosted.current = showPost;
        if (outOfSight) {
          setDiscarded(undefined);
          setSaved(false);
          setUndeleted(undefined);
          setDraftNotice(undefined);
        }
        setPosted(outOfSight ? (stays ? "staying" : "passing") : undefined);
      },
      drafts: () => {
        setListing(true);
      },
      draft: (id) => {
        onOpen({ kind: "draft", id });
      },
    };
  });
  useEffect(
    () =>
      serveStanding({
        closed: (d) => service.current?.closed(d),
        sent: (outOfSight, stays, showPost) => service.current?.sent(outOfSight, stays, showPost),
        drafts: () => service.current?.drafts(),
        draft: (id) => service.current?.draft(id),
      }),
    [],
  );

  /** Opens the reader's draft of `id` in the composer once it is read; the post being written, `back`, is left. */
  const openDraft = (id: string, schedule: boolean, back: Draft | undefined) => {
    load(id, writes, settings).then(
      (draft) => {
        if (back !== undefined && back.saved?.id !== id && written(back)) void kept.keep(back, writes, settings);
        // The draft of an article opens in the article editor, in the layer's place.
        if (draft === "article") {
          if (back !== undefined) left.current = true;
          close();
          onOpenArticle?.(id);
          return;
        }
        show({ kind: "compose", draft, id: draft.key, schedule });
      },
      // Not read (deleted since): the list is read again, without it.
      () => undefined,
    );
  };

  // A new post still on its way from the composer kept on the screen, which went, is the one a new post opens with,
  // being sent: it is no post to write again.
  const onWay = target?.kind === "new" ? flying() : undefined;
  const start =
    target &&
    target.kind !== "draft" &&
    (initial ??
      (target.kind === "handed" && target.fill !== undefined
        ? filledDraft(target.target, target.fill, settings, crypto.randomUUID())
        : undefined) ??
      onWay ??
      (key && kept.get(key)) ??
      emptyDraft(target.kind === "handed" ? target.target : target, settings, crypto.randomUUID()));
  const composing =
    screen?.kind === "compose"
      ? screen
      : screen === undefined && start
        ? { kind: "compose" as const, draft: start, id: key ?? "", schedule: false }
        : undefined;
  const track = (d: Draft) => {
    latest.current = { key: targetKey(d.target), draft: d };
  };
  return (
    <>
      {/* A composer that was left leaves by its motion, then unmounts. */}
      <ModalPresence>
        {target && composing && (
          <Open
            // One composer per opening: it mounts once when opened, and a closed one comes back as a new one.
            key={composing.id}
            initial={composing.draft}
            layer={!inline}
            phone={phone}
            pickerSheet={pickerSheet}
            note={note}
            track={track}
            onLeave={leave}
            onLanded={() => {
              left.current = true;
              close();
            }}
            onDrafts={(d) => {
              show({ kind: "drafts", back: d });
            }}
            onNewer={(d) => {
              if (d.saved) openDraft(d.saved.id, false, undefined);
            }}
            phase={
              screen === undefined
                ? (specimen.phase ?? (onWay !== undefined && start === onWay ? { kind: "posting" } : undefined))
                : undefined
            }
            opened={composing.schedule ? "schedule" : screen === undefined ? specimen.opened : undefined}
            unloaded={screen === undefined ? specimen.unloaded : undefined}
          />
        )}
        {target && screen?.kind === "drafts" && (
          <Drafts
            key="drafts"
            layer={!inline}
            phone={phone}
            onBack={() => {
              const back = screen.back;
              if (back === undefined) close();
              else show({ kind: "compose", draft: back, id: crypto.randomUUID(), schedule: false });
            }}
            onClose={() => {
              // Back to the post as it was, as Back goes.
              const back = screen.back;
              if (back === undefined) close();
              else show({ kind: "compose", draft: back, id: crypto.randomUUID(), schedule: false });
            }}
            onDismiss={() => {
              if (screen.back === undefined) close();
              else leave("dismiss", screen.back);
            }}
            onOpen={(id, schedule) => {
              openDraft(id, schedule, screen.back);
            }}
          />
        )}
        {!target && listing && (
          // Opened from the composer kept on the screen, which keeps its post: Back and close leave the list, and a
          // draft opens in the composer over the screen, read from the server.
          <Drafts
            key="listing"
            layer={!inline}
            phone={phone}
            onBack={() => {
              setListing(false);
            }}
            onClose={() => {
              setListing(false);
            }}
            onDismiss={() => {
              setListing(false);
            }}
            onOpen={(id, schedule) => {
              setListing(false);
              onOpen({ kind: "draft", id, schedule });
            }}
          />
        )}
      </ModalPresence>
      {posted && (
        <UndoNotice
          action={t("compose.posted.show")}
          inline={inline}
          onAction={() => {
            setPosted(undefined);
            if (showPosted.current) showPosted.current();
            else showNewest(document);
          }}
        >
          {t("compose.posted")}
        </UndoNotice>
      )}
      {discarded && (
        <UndoNotice
          action={t("compose.undo")}
          inline={inline}
          onAction={() => {
            setDiscarded(undefined);
            // A new post goes back into the composer kept on the screen, where one stands.
            const standing = discarded.target.kind === "new" ? standingComposer() : undefined;
            if (standing !== undefined) {
              standing.bring(discarded);
              return;
            }
            kept.set(targetKey(discarded.target), discarded);
            onOpen(discarded.target);
          }}
        >
          {t("compose.discarded")}
        </UndoNotice>
      )}
      {saved && <UndoNotice inline={inline}>{t("compose.saved")}</UndoNotice>}
      {draftNotice && (
        <UndoNotice
          action={t(
            draftNotice.kind === "saved"
              ? "compose.draft_saved.open"
              : draftNotice.kind === "unsaved"
                ? "compose.retry"
                : "compose.conflict.open",
          )}
          inline={inline}
          onAction={() => {
            setDraftNotice(undefined);
            if (draftNotice.kind === "unsaved") saveClosed(draftNotice.draft);
            else onOpen({ kind: "draft", id: draftNotice.id });
          }}
        >
          {t(
            draftNotice.kind === "saved"
              ? "compose.draft_saved"
              : draftNotice.kind === "unsaved"
                ? "compose.draft_unsaved"
                : "compose.conflict",
          )}
        </UndoNotice>
      )}
      {undeleted && (
        <UndoNotice
          action={t("compose.retry")}
          inline={inline}
          onAction={() => {
            deleteDraft(undeleted);
          }}
        >
          {t("compose.drafts.delete.failed")}
        </UndoNotice>
      )}
    </>
  );
}
