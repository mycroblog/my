// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on the screen (ADR-0110 §11, #4214): the composer's own form and logic (composer.tsx,
// use-composer.ts) in the frame held at the head of its column, where the app puts it for a reader who chose it (each
// timeline, from `tablet`). It writes the page's one new post, the one the composer over the screen opens for New post
// (standing.ts, layer.tsx), and it is whole and live at every moment, so nothing opens or closes it; this decides what
// each way of leaving does.
//
// - Post: the post goes into the home timeline at once (app-data), the composer is empty again in place, and the
//   focus goes to the screen's heading. Sent from further down the timeline, where it lands out of sight, the layer
//   says so with Show the post, until the reader is at the timeline's head. On a timeline that may not list the post
//   (`onShow`), the layer says so wherever the reader is, and Show the post opens it.
// - Schedule, or Save as draft: the post is kept on the server, and the composer is empty again.
// - Escape in what is written, or Discard the post in the drafts' menu, with a written post: it is discarded, and the
//   layer's notice offers Undo for a moment, which puts it back here with the caret (in the composer over the screen
//   once the reader is elsewhere); what was written since is kept as a post left by accident. Not while it is sent.
// - The composer goes while something is written (the reader leaves the screen, turns the option off, or the window
//   gets narrower than `tablet`): the post is kept as the layer keeps one left by accident, on this page and as a
//   draft on the server, without a word, and it is here again when the composer is: at once in the one of the timeline
//   the reader went to. Emptied by hand, it is forgotten.
// - It goes while its post is sent (or scheduled, or saved): the post goes on, as the page's post on its way
//   (standing.ts), no post to write meanwhile and never a draft, which would be posted twice. A composer of the new
//   post that opens meanwhile, this one when it is back or the one over the screen from New post, holds it as being
//   sent, and nothing leaves it. Once it went out it is nowhere on the page: this one is empty again, and the one over
//   the screen closes. Refused, or unanswered, a composer that holds it says so, as of a post of its own; with none,
//   it is kept as a post left by accident.
// - The drafts' menu opens the reader's drafts and scheduled posts over the screen (the layer's), and a draft opens in
//   the composer over the screen; what is written here stays.
// - With nothing written, it takes the new post the page keeps as soon as the page keeps one (the composer over the
//   screen was left by accident with it), without the caret; with something written, it keeps its own.
//
// New post, where a composer stands, gives its text the caret at its end (`giveComposerCaret`): the app asks before
// it opens the composer over the screen.

import { statusPath } from "@my/app-components";
import { useComposeSettings, useComposeWrites, type ComposeSettings, type Status } from "@my/app-data";
import { focusFrameHeading } from "@my/design-system";
import { createContext, use, useEffect, useRef, useState, type ReactNode } from "react";
import type { ComposerCaret, ComposerViewProps } from "./composer";
import type { KeptWrites } from "./kept";
import { ComposerView } from "./layer";
import { emptyDraft, targetKey, written, type Draft, type Target } from "./model";
import { fly, flying, kept, land, letGo, showFlight, stand, standingComposer, standingLayer } from "./standing";
import { isAnswer, useComposer, type Answer, type Phase } from "./use-composer";

/** What it writes: the page's new post. */
const target: Target = { kind: "new" };
const key = targetKey(target);

/** A story's specimen of the composer kept on the screen: what it stands with. */
export type StandingSpecimen = {
  /** The draft it stands with, in place of the one kept or an empty one. */
  readonly initial?: Draft | undefined;
  /** The phase it stands in. */
  readonly phase?: Phase | undefined;
  /** What is open in it (the drafts' menu). */
  readonly opened?: ComposerViewProps["opened"];
  /** A post went from it: once the timeline's head is out of sight, the layer says so, and keeps saying it. */
  readonly sent?: boolean | undefined;
};

/** A specimen as the composers under it take it: the first to stand takes it, and the ones after stand as the app's. */
type SpecimenGiven = { readonly take: () => StandingSpecimen; readonly taken: () => void };

const none: StandingSpecimen = {};
const Specimen = createContext<SpecimenGiven>({ take: () => none, taken: () => undefined });

/**
 * Gives the composer kept on the screen inside it what a story's specimen stands with, as the story is drawn first:
 * the first composer to stand takes it, and one that stands after it (the reader left the screen and came back) holds
 * what the page kept, as in the app.
 */
export function StandingComposerSpecimen({ value, children }: { value: StandingSpecimen; children: ReactNode }) {
  const [given] = useState<SpecimenGiven>(() => {
    let stood = false;
    return {
      take: () => (stood ? none : value),
      taken: () => {
        stood = true;
      },
    };
  });
  return <Specimen value={given}>{children}</Specimen>;
}

/** The answer of a write of `draft` that was on its way when the composer went. */
function answered(draft: Draft, answer: Answer, writes: KeptWrites, settings: ComposeSettings): void {
  // Gone out, it is let go before the composers that hold it start anew.
  if (answer.kind === "out") letGo(draft, writes);
  if (land(draft, answer) || answer.kind === "out") return;
  // Refused or unanswered, with no composer to say so: a post left by accident, sent again under a new key once the
  // server answered; a post the page keeps already stays the page's.
  const other = kept.get(key);
  void kept.keep(isAnswer(answer.error) ? { ...draft, answers: (draft.answers ?? 0) + 1 } : draft, writes, settings);
  if (other !== undefined && other.key !== draft.key) kept.set(key, other);
  standingComposer()?.offer();
}

/**
 * What the composer does as it goes, with what it held last: `sent`, the write of it on its way; `out`, what it held
 * went out already.
 */
function leave(
  draft: Draft,
  sent: Draft | undefined,
  out: boolean,
  writes: KeptWrites,
  settings: ComposeSettings,
): void {
  // On its way, the post goes on, as the page's: a draft of it on the server would be posted again.
  if (sent !== undefined) fly(sent);
  // The composer of the timeline the reader went to stands already: it takes what this one held.
  if (flying()?.key === draft.key) standingComposer()?.hold();
  // Held here on its way from the composer before, it goes on as it did; gone out, it was let go.
  if (sent !== undefined || flying()?.key === draft.key || out) return;
  if (written(draft)) {
    void kept.keep(draft, writes, settings);
    standingComposer()?.offer();
  }
  // Emptied by hand, it is forgotten; a post the composer over the screen kept for a new one meanwhile stays.
  else if ((kept.get(key)?.key ?? draft.key) === draft.key) kept.forget(draft, writes);
}

export type StandingComposerProps = {
  /** The emoji picker opens in a sheet (the app's choice on a phone's viewport), else in a popover. */
  pickerSheet?: boolean | undefined;
  /** Opens the post at `href`: given on a timeline that may not list a post sent from it (any but Home). */
  onShow?: ((href: string) => void) | undefined;
};

/** The composer kept on the screen, with the new post kept on this page, or an empty one. */
export function StandingComposer(props: StandingComposerProps) {
  // It stands anew to hold a post on its way that the composer of the timeline before left as it went.
  const [stood, setStood] = useState(0);
  return (
    <Stands
      key={stood}
      {...props}
      onHold={() => {
        setStood((n) => n + 1);
      }}
    />
  );
}

function Stands({ pickerSheet = false, onShow, onHold }: StandingComposerProps & { onHold: () => void }) {
  const given = use(Specimen);
  const [specimen] = useState(given.take);
  useEffect(() => {
    // A specimen's draft is the page's new post: one an earlier story left is not.
    if (specimen.initial !== undefined) kept.delete(key);
    given.taken();
  }, [given, specimen]);
  const settings = useComposeSettings();
  const writes = useComposeWrites();
  // The page's post on its way is held as being sent; else it stands with the one the page keeps, or an empty one.
  const [initial] = useState(
    () => specimen.initial ?? flying() ?? kept.get(key) ?? emptyDraft(target, settings, crypto.randomUUID()),
  );
  const [onWay] = useState(() => specimen.initial === undefined && flying() === initial);
  const caret = useRef<ComposerCaret>(null);
  // What follows a post that went out, said once the composer is there.
  const after = useRef<(draft: Draft, posted?: Status) => void>(() => undefined);
  const c = useComposer(
    initial,
    {
      onPosted: (status, draft) => {
        after.current(draft, status);
      },
      onKept: (draft) => {
        after.current(draft);
      },
      onLeftAnswer: (draft, answer) => {
        answered(draft, answer, writes, settings);
      },
    },
    specimen.phase ?? (onWay ? { kind: "posting" } : undefined),
  );

  // An empty one nobody wrote in starts from the reader's settings as they are read: its audience, its language.
  const untouched = useRef<Draft | undefined>(written(initial) ? undefined : initial);
  const fresh = () => {
    const draft = emptyDraft(target, settings, crypto.randomUUID());
    untouched.current = draft;
    return draft;
  };
  /** What it starts anew with: the new post the page keeps, or an empty one. */
  const anew = () => {
    const back = kept.get(key);
    if (back === undefined) return fresh();
    untouched.current = undefined;
    return back;
  };
  // The post that went out of it last: what it holds of it until it is drawn anew is no post to keep.
  const out = useRef<string | undefined>(undefined);
  const starts = `${settings.visibility}/${settings.language}/${JSON.stringify(settings.policy)}`;
  const started = useRef(starts);
  useEffect(() => {
    if (started.current === starts) return;
    started.current = starts;
    if (c.draft === untouched.current) c.reset(fresh());
  });

  // Whether the timeline's head is in view under it, and whether a post went that nothing was said about yet.
  const head = useRef(true);
  const [atHead, setAtHead] = useState(true);
  const unsaid = useRef(specimen.sent === true);
  const said = useRef(false);
  const [landings, setLandings] = useState(0);
  const stays = specimen.sent === true;
  useEffect(() => {
    if (head.current) {
      // At the head the post shows under the composer, or the reader has come to it.
      if (!stays) unsaid.current = false;
      if (said.current) standingLayer()?.sent(false);
      said.current = false;
    } else if (unsaid.current) {
      unsaid.current = false;
      said.current = true;
      standingLayer()?.sent(true, stays);
    }
  }, [atHead, landings, stays]);

  // A discarded post brought back takes the caret once it is in the text.
  const [brought, setBrought] = useState(0);
  useEffect(() => {
    if (brought > 0) caret.current?.take();
  }, [brought]);

  const live = useRef({ c, writes, settings, anew, onHold });
  useEffect(() => {
    live.current = { c, writes, settings, anew, onHold };
    after.current = (draft, posted) => {
      out.current = draft.key;
      letGo(draft, writes);
      c.reset(anew());
      if (posted === undefined) return;
      // The caret leaves it: Post waits again, a touch keyboard goes down, and the timeline's keys are free.
      focusFrameHeading(document);
      if (onShow !== undefined) {
        const href = statusPath(posted);
        standingLayer()?.sent(true, false, () => {
          onShow(href);
        });
        return;
      }
      unsaid.current = true;
      setLandings((n) => n + 1);
    };
  });

  // The page's post on its way, held here as being sent: its answer comes here.
  useEffect(
    () =>
      showFlight(initial, (answer, draft) => {
        const { c: now, anew: again } = live.current;
        if (answer.kind === "refused") {
          now.refuse(draft, answer.error);
          return;
        }
        out.current = draft.key;
        now.reset(again());
      }),
    [initial],
  );

  // The app and the layer reach it while it stands.
  useEffect(() => {
    /** With nothing written, it takes the new post the page keeps; whether it did. */
    const adopt = () => {
      const { c: now } = live.current;
      const back = kept.get(key);
      if (back === undefined || back.key === now.draft.key) return false;
      if (written(now.draft) || now.phase.kind === "posting") return false;
      untouched.current = undefined;
      now.reset(back);
      return true;
    };
    return stand({
      take: () => {
        // Inside the press, so that a touch keyboard comes up.
        caret.current?.take();
        if (adopt()) setBrought((n) => n + 1);
      },
      offer: () => {
        adopt();
      },
      hold: () => {
        const { c: now, onHold: again } = live.current;
        const onWay = flying();
        if (onWay !== undefined && onWay.key !== now.draft.key && !written(now.draft)) again();
      },
      bring: (draft) => {
        const { c: now, writes: w, settings: s } = live.current;
        // While its post is sent nothing takes its place: the page keeps the one brought until it starts anew.
        if (now.phase.kind === "posting") {
          kept.set(key, draft);
          return;
        }
        caret.current?.take();
        if (written(now.draft)) {
          void kept.keep(now.draft, w, s);
          kept.delete(key);
        }
        untouched.current = undefined;
        now.reset(draft);
        setBrought((n) => n + 1);
      },
    });
  }, []);

  // As it goes, what it holds is kept, or forgotten; not when it is only drawn anew at once.
  const here = useRef(true);
  useEffect(() => {
    here.current = true;
    return () => {
      here.current = false;
      queueMicrotask(() => {
        if (here.current) return;
        const { c: last, writes: w, settings: s } = live.current;
        leave(last.draft, last.sending(), out.current === last.draft.key, w, s);
      });
    };
  }, []);

  return (
    <ComposerView
      c={c}
      layer={false}
      pickerSheet={pickerSheet}
      opened={specimen.opened}
      standing={{
        caret,
        onHeadChange: (at) => {
          head.current = at;
          setAtHead(at);
        },
      }}
      onClose={() => {
        if (c.phase.kind === "posting") return;
        const layer = standingLayer();
        if (layer) layer.closed(c.draft);
        else kept.forget(c.draft, writes);
        c.reset(fresh());
      }}
      // A link out of it (the language's setting, Account status) leaves the screen, which keeps what is written.
      onDismiss={() => undefined}
      onSaveDraft={c.keep}
      onDrafts={() => {
        // Not while what was written is being sent: its answer comes here.
        if (c.phase.kind !== "posting") standingLayer()?.drafts();
      }}
      onNewer={() => {
        if (c.draft.saved) standingLayer()?.draft(c.draft.saved.id);
      }}
    />
  );
}
