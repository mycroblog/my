// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on the screen (ADR-0110 §11, #4214): the composer's own form and logic (composer.tsx,
// use-composer.ts) in the frame held at the head of its column, where the app puts it for a reader who chose it (Home,
// from `tablet`). It writes the page's one new post, the one the composer over the screen opens for New post
// (standing.ts, layer.tsx), and it is whole and live at every moment, so nothing opens or closes it; this decides what
// each way of leaving does.
//
// - Post: the post goes into the home timeline at once (app-data), the composer is empty again in place, and the
//   focus goes to the screen's heading. Sent from further down the timeline, where it lands out of sight, the layer
//   says so with Show the post, until the reader is at the timeline's head.
// - Schedule, or Save as draft: the post is kept on the server, and the composer is empty again.
// - Escape in what is written, or Discard the post in the drafts' menu, with a written post: it is discarded, and the
//   layer's notice offers Undo for a moment, which puts it back here with the caret (in the composer over the screen
//   once the reader is elsewhere); what was written since is kept as a post left by accident. Not while it is sent.
// - The composer goes while something is written (the reader leaves the screen, turns the option off, or the window
//   gets narrower than `tablet`): the post is kept as the layer keeps one left by accident, on this page and as a
//   draft on the server, without a word, and it is here again when the composer is. Emptied by hand, it is forgotten.
// - It goes while its post is sent: the post goes on, kept on this page alone meanwhile, never as a draft, which
//   would be posted twice; posted, it is let go, here too if the composer is back with it.
// - The drafts' menu opens the reader's drafts and scheduled posts over the screen (the layer's), and a draft opens in
//   the composer over the screen; what is written here stays.
//
// New post, where a composer stands, gives its text the caret at its end (`giveComposerCaret`): the app asks before
// it opens the composer over the screen.

import { useComposeSettings, useComposeWrites, type ComposeSettings } from "@my/app-data";
import { focusFrameHeading } from "@my/design-system";
import { createContext, use, useEffect, useRef, useState, type ReactNode } from "react";
import type { ComposerCaret, ComposerViewProps } from "./composer";
import type { KeptWrites } from "./kept";
import { ComposerView } from "./layer";
import { emptyDraft, targetKey, written, type Draft, type Target } from "./model";
import { kept, stand, standingComposer, standingLayer } from "./standing";
import { useComposer, type Phase } from "./use-composer";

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

/**
 * A post sent from the composer kept on the screen was posted once that composer had gone: the page lets it go, and a
 * composer that stands again with it starts anew.
 */
function landedLate(draft: Draft, writes: KeptWrites): void {
  if (kept.get(key)?.key === draft.key) kept.settle(draft, writes);
  standingComposer()?.landed(draft);
}

/** What the composer does as it goes, with what it held last. */
function leave(draft: Draft, posting: boolean, writes: KeptWrites, settings: ComposeSettings): void {
  // In flight, the post goes on: a draft of it on the server would be posted again.
  if (posting) kept.set(key, draft);
  else if (written(draft)) void kept.keep(draft, writes, settings);
  // Emptied by hand, it is forgotten; a post the composer over the screen kept for a new one meanwhile stays.
  else if ((kept.get(key)?.key ?? draft.key) === draft.key) kept.forget(draft, writes);
}

export type StandingComposerProps = {
  /** The emoji picker opens in a sheet (the app's choice on a phone's viewport), else in a popover. */
  pickerSheet?: boolean | undefined;
};

/** The composer kept on the screen, with the new post kept on this page, or an empty one. */
export function StandingComposer({ pickerSheet = false }: StandingComposerProps) {
  const given = use(Specimen);
  const [specimen] = useState(given.take);
  useEffect(() => {
    // A specimen's draft is the page's new post: one an earlier story left is not.
    if (specimen.initial !== undefined) kept.delete(key);
    given.taken();
  }, [given, specimen]);
  const settings = useComposeSettings();
  const writes = useComposeWrites();
  const [initial] = useState(
    () => specimen.initial ?? kept.get(key) ?? emptyDraft(target, settings, crypto.randomUUID()),
  );
  const caret = useRef<ComposerCaret>(null);
  // What follows a post that went out, said once the composer is there.
  const after = useRef<(how: "posted" | "kept", draft: Draft) => void>(() => undefined);
  const c = useComposer(
    initial,
    {
      onPosted: (_status, draft) => {
        after.current("posted", draft);
      },
      onKept: (draft) => {
        after.current("kept", draft);
      },
      onPostedLeft: (_status, draft) => {
        landedLate(draft, writes);
      },
    },
    specimen.phase,
  );

  // An empty one nobody wrote in starts from the reader's settings as they are read: its audience, its language.
  const untouched = useRef<Draft | undefined>(written(initial) ? undefined : initial);
  const fresh = () => {
    const draft = emptyDraft(target, settings, crypto.randomUUID());
    untouched.current = draft;
    return draft;
  };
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

  const live = useRef({ c, writes, settings });
  useEffect(() => {
    live.current = { c, writes, settings };
    after.current = (how, draft) => {
      kept.settle(draft, writes);
      c.reset(fresh());
      if (how !== "posted") return;
      // The caret leaves it: Post waits again, a touch keyboard goes down, and the timeline's keys are free.
      focusFrameHeading(document);
      unsaid.current = true;
      setLandings((n) => n + 1);
    };
  });

  // The app and the layer reach it while it stands.
  useEffect(
    () =>
      stand({
        take: () => {
          const { c: now, writes: w, settings: s } = live.current;
          // Inside the press, so that a touch keyboard comes up.
          caret.current?.take();
          const back = kept.get(key);
          if (back === undefined || back.key === now.draft.key) return;
          // A post kept for a new one since (a discarded one, by Undo) is the one to write on: what was written here
          // since is kept as a post left by accident.
          if (written(now.draft)) void kept.keep(now.draft, w, s);
          kept.delete(key);
          untouched.current = undefined;
          now.reset(back);
          setBrought((n) => n + 1);
        },
        landed: (draft) => {
          const { c: now } = live.current;
          if (now.draft.key !== draft.key) return;
          // Written on since, it is a post of its own, sent under a key of its own.
          if (now.draft.text === draft.text) now.reset(fresh());
          else now.reset({ ...now.draft, key: crypto.randomUUID(), saved: undefined });
        },
      }),
    [],
  );

  // As it goes, what it holds is kept, or forgotten; not when it is only drawn anew at once.
  const here = useRef(true);
  useEffect(() => {
    here.current = true;
    return () => {
      here.current = false;
      queueMicrotask(() => {
        if (here.current) return;
        const { c: last, writes: w, settings: s } = live.current;
        leave(last.draft, last.phase.kind === "posting", w, s);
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
