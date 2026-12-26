// SPDX-License-Identifier: AGPL-3.0-only

// The composer's logic, without its view (ADR-0025 §4): the draft being written (model.ts), the uploads of its images
// (each with a failed upload's retry), the post replied to or quoted, read from the cache or the server, and the post
// itself, or the edit of the reader's post. A post the server refuses keeps the draft and says why in the server's own
// words, beside the input the server named; one that got no answer says that it did not finish, and Post sends it again with the same Idempotency-Key, so
// that it is posted once (an edit sent again is the same edit), while one the server answered goes with a new key. A post saved as a draft on the server (ADR-0156) is
// saved over it and published from it; one with a time is saved and scheduled instead, and Save as draft keeps it so;
// a save refused for a newer draft saved elsewhere is the conflict (§9). A draft no longer on the server may have been
// posted (by its schedule, or by a publication whose answer was lost): it is not saved again as a new one, which would
// post it twice, and what was written stays, to be posted as a new post only when the reader asks for it. A post on an
// event's board (and a reply to one of its posts) goes to the board, and is never a draft of the server's. A composer
// that stays where it is after a post left it (the one kept on the screen, on-screen.tsx) starts anew in place
// (`reset`); one left while a write of it was on its way tells how the write was answered (`onLeftAnswer`), and a
// composer that shows that post meanwhile, being sent, says a refusal of it as of its own (`refuse`).

import {
  DraftConflictError,
  DraftGoneError,
  hookRefusalOf,
  restrictionRefused,
  useComposeSettings,
  useComposeWrites,
  useStatus,
  type ComposeSettings,
  type HookRefusal,
  type SavedDraft,
  type Status,
} from "@my/app-data";
import { ProblemError } from "@mycroblog/mykit";
import { useEffect, useRef, useState } from "react";
import { placeRefusal, type FieldMembers, type Refused } from "../field-errors";
import {
  answering,
  boardOf,
  composerMembers,
  maxAttachments,
  onServer,
  postable,
  postKey,
  problemsOf,
  toBoardPost,
  toDraft,
  toEdit,
  toStatus,
  type Attachment,
  type Draft,
  type Problems,
} from "./model";
import { rememberTags } from "./recent-tags";

/**
 * Where the post is: being written, being sent, refused (with what the server said, if it said anything, and the input
 * it is about, if it named one: field-errors.ts; and, for a post the server's automated review refused, the refusal
 * as its author may appeal it: refused.tsx), its draft refused for a newer one saved elsewhere since it was opened
 * (ADR-0156 §9), or its draft gone from the server.
 */
export type Phase =
  | { kind: "editing" }
  | { kind: "posting" }
  | ({
      kind: "failed";
      appeal?: HookRefusal | undefined;
      /** A moderation action on the reader's account keeps them from posting: the alert leads to Account status. */
      restricted?: true | undefined;
    } & Refused<string>)
  | { kind: "conflict" }
  | { kind: "gone" };

export type Composer = {
  readonly draft: Draft;
  /** The draft it opened with, once the post it answers filled it in (a reply's mentions): what it changed since. */
  readonly from: Draft;
  readonly settings: ComposeSettings;
  /** The post replied to or quoted, once read. */
  readonly answered: Status | undefined;
  readonly problems: Problems;
  readonly phase: Phase;
  /** Post was pressed with a problem: the problems show. */
  readonly checked: boolean;
  readonly change: (patch: Partial<Draft>) => void;
  readonly addFiles: (files: readonly File[]) => void;
  readonly retry: (key: string) => void;
  readonly describe: (key: string, description: string) => void;
  readonly remove: (key: string) => void;
  /**
   * Posts the draft, or schedules it while it has a time, or shows what keeps it from being sent; `onPosted` hears the
   * posted status, `onKept` the draft scheduled. With its draft gone from the server, it lets that draft go and posts
   * what is written now as a new post, with a new Idempotency-Key.
   */
  readonly submit: () => void;
  /** Keeps the draft on the server as it is, with its time if it has one; `onKept` hears it. */
  readonly keep: () => void;
  /** Starts anew with `draft` in place of what it holds, being written, with no problem shown. */
  readonly reset: (draft: Draft) => void;
  /** The draft of the write on its way (a post, a schedule, a save), as it was sent, until its answer is here. */
  readonly sending: () => Draft | undefined;
  /**
   * Holds `d`, whose write another composer sent and left on its way, refused with `e`: as a post of its own refused.
   */
  readonly refuse: (d: Draft, e: unknown) => void;
};

/**
 * How a write was answered: the post went out (posted, or kept on the server), or the write was refused or got no
 * answer (`error`).
 */
export type Answer = { readonly kind: "out" } | { readonly kind: "refused"; readonly error: unknown };

/** What the composer tells of a post that left it. */
export type ComposerEvents = {
  /** It was posted (or the edit saved): the status, and the draft it came from. */
  readonly onPosted: (status: Status, draft: Draft) => void;
  /** It was kept on the server as a draft, or scheduled. */
  readonly onKept: (draft: Draft) => void;
  /**
   * A write of it was answered once the composer had been left while the write was on its way: the draft as it was
   * sent, with the server draft saved of it meanwhile. Nothing else hears of it.
   */
  readonly onLeftAnswer?: ((draft: Draft, answer: Answer) => void) | undefined;
};

/**
 * The phase of a write refused with `e`: for a newer draft saved elsewhere, for a draft gone, or with what the server
 * said, beside the input of `members` it is about, and whether a restriction of the reader's account refused it.
 */
export function failedPhase(e: unknown, members: FieldMembers<string>): Phase {
  if (e instanceof DraftConflictError) return { kind: "conflict" };
  if (e instanceof DraftGoneError) return { kind: "gone" };
  const appeal = hookRefusalOf(e);
  return {
    kind: "failed",
    ...placeRefusal(e, members),
    ...(appeal === undefined ? {} : { appeal }),
    ...(restrictionRefused(e) ? { restricted: true } : {}),
  };
}

/**
 * Whether a write failed with an answer of the server, after which its post goes with a new Idempotency-Key: the key is
 * for the retries of a write that got no answer. The answer that the first request with the key is still being carried
 * out is none: the post may yet be made.
 */
export function isAnswer(e: unknown): boolean {
  return e instanceof ProblemError && e.type !== "/api/v1/problems/idempotency-key-in-use";
}

let next = 0;
const newKey = () => `a${String((next += 1))}`;

/** Whether two times (ISO 8601), either of them none, are the same moment. */
const sameTime = (a: string | undefined, b: string | undefined) =>
  a === undefined || b === undefined ? a === b : Date.parse(a) === Date.parse(b);

/** The composer of `initial`, which tells what left it to `events`. */
export function useComposer(
  initial: Draft,
  { onPosted, onKept, onLeftAnswer }: ComposerEvents,
  initialPhase: Phase = { kind: "editing" },
): Composer {
  const settings = useComposeSettings();
  const writes = useComposeWrites();
  const [draft, setDraft] = useState(initial);
  const [phase, setPhase] = useState<Phase>(initialPhase);
  const [checked, setChecked] = useState(false);
  const id = initial.target.kind === "reply" || initial.target.kind === "quote" ? initial.target.id : undefined;
  const { status: answered } = useStatus(id);

  // A composer that was left (its drafts opened in its place, or the app closed it) hears nothing of what it sent: what
  // left it decided already what becomes of the post, or hears the answer in its place (`onLeftAnswer`).
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  // The write on its way, with the server draft saved of it meanwhile, until its answer is here.
  const onWay = useRef<Draft | undefined>(undefined);
  /** The write of `d` is answered: `d` as it was sent, with the server draft saved of it meanwhile. */
  const sentOf = (d: Draft): Draft => {
    const sent = onWay.current;
    if (sent?.key !== d.key) return d;
    onWay.current = undefined;
    return sent;
  };

  // A reply mentions whom it answers, once the post is read; the reader's own writing is never replaced. The draft it
  // opened with takes the same, so that the fill is no change of the reader's.
  const [from, setFrom] = useState(initial);
  const took = useRef(false);
  useEffect(() => {
    if (answered === undefined || took.current) return;
    took.current = true;
    setDraft((d) => answering(d, answered, settings.viewer));
    setFrom((d) => answering(d, answered, settings.viewer));
  }, [answered, settings.viewer]);

  const change = (patch: Partial<Draft>) => {
    setDraft((d) => ({ ...d, ...patch }));
    if (phase.kind === "failed") setPhase({ kind: "editing" });
  };
  const update = (key: string, patch: Partial<Attachment>) => {
    setDraft((d) => ({ ...d, attachments: d.attachments.map((a) => (a.key === key ? { ...a, ...patch } : a)) }));
  };

  const upload = (key: string, file: File) => {
    update(key, { state: "uploading" });
    writes
      .upload(file, {
        onProcessing: () => {
          update(key, { state: "processing" });
        },
      })
      .then(
        (media) => {
          update(key, {
            state: "ready",
            media,
            ...(media.preview_url === undefined ? {} : { preview: media.preview_url }),
          });
        },
        // Refused, unprocessable, or no answer: the row offers to upload it again.
        () => {
          update(key, { state: "failed" });
        },
      );
  };

  /** Reads a draft's file of `id` again, which could not be read when the draft was opened. */
  const reread = (key: string, id: string) => {
    update(key, { state: "processing" });
    writes.media(id).then(
      (media) => {
        // One the server could not process is no image the post may carry, nor one to keep.
        if (media.state === "failed") update(key, { state: "failed", id: undefined, media });
        else update(key, { state: "ready", id: undefined, media, preview: media.preview_url ?? media.url });
      },
      // Not read again: it stays the server's, kept by its ID, with its retry.
      () => {
        update(key, { state: "failed" });
      },
    );
  };

  /**
   * Saves `d` over the draft it was saved as, refused for a newer one saved elsewhere (ADR-0156 §9), then, with
   * `schedule`, sets, moves or takes back its schedule to match its time. Each answer is kept with the draft, so that
   * after a failure the next save goes over the draft saved.
   */
  const store = async (d: Draft, schedule: boolean): Promise<SavedDraft> => {
    const hold = (s: SavedDraft) => {
      setDraft((x) => ({ ...x, saved: s }));
      if (onWay.current?.key === d.key) onWay.current = { ...onWay.current, saved: s };
      return s;
    };
    // An image still uploading, or failed, is not kept: the server has no file of it (but a draft's it could not read).
    const ready = { ...d, attachments: d.attachments.filter(onServer) };
    const saved = hold(await writes.saveDraft(toDraft(ready, settings), d.saved, { onConflict: "refuse" }));
    if (!schedule || sameTime(d.scheduledAt, saved.scheduledAt)) return saved;
    return hold(
      d.scheduledAt === undefined ? await writes.unschedule(saved.id) : await writes.schedule(saved.id, d.scheduledAt),
    );
  };
  /** Says that a write of `d` was refused with `e`. */
  const say = (d: Draft, e: unknown) => {
    if (isAnswer(e)) setDraft((x) => (x.key === d.key ? { ...x, answers: (x.answers ?? 0) + 1 } : x));
    setPhase(failedPhase(e, composerMembers(d)));
  };
  /** A write of `d` refused. */
  const refused = (d: Draft) => (e: unknown) => {
    const sent = sentOf(d);
    if (mounted.current) say(d, e);
    else onLeftAnswer?.(sent, { kind: "refused", error: e });
  };
  /** `d` kept on the server. */
  const kept = (d: Draft) => {
    const sent = sentOf(d);
    if (mounted.current) onKept(d);
    else onLeftAnswer?.(sent, { kind: "out" });
  };

  /** Posts `d`, or schedules it while it has a time, or shows what keeps it from being sent. */
  const send = (d: Draft) => {
    if (phase.kind === "posting") return;
    if (!postable(problemsOf(d, settings))) {
      setChecked(true);
      return;
    }
    setPhase({ kind: "posting" });
    onWay.current = d;
    const { target } = d;
    const board = boardOf(target);
    if (d.scheduledAt !== undefined && target.kind !== "edit" && board === undefined) {
      store(d, true).then(() => {
        kept(d);
      }, refused(d));
      return;
    }
    // A post saved as a draft is published from it, as it is written now; the server deletes the draft.
    // A post on an event's board goes to the board, never through a draft of the server's.
    const sent =
      target.kind === "edit"
        ? writes.edit(target.id, toEdit(d))
        : board !== undefined
          ? writes.postOnBoard(board, toBoardPost(d, settings), postKey(d))
          : d.saved === undefined
            ? writes.post(toStatus(d, settings), postKey(d))
            : store(d, false).then((saved) => writes.publish(saved.id));
    sent.then((status) => {
      rememberTags(d.text);
      const sent = sentOf(d);
      if (mounted.current) onPosted(status, d);
      else onLeftAnswer?.(sent, { kind: "out" });
    }, refused(d));
  };

  return {
    draft,
    from,
    settings,
    answered,
    problems: problemsOf(draft, settings),
    phase,
    checked,
    change,
    addFiles: (files) => {
      const room = maxAttachments - draft.attachments.length;
      const added = files.slice(0, Math.max(0, room)).map((file): Attachment => ({
        key: newKey(),
        file,
        preview: file.type.startsWith("image/") ? URL.createObjectURL(file) : undefined,
        state: "uploading",
        description: "",
      }));
      setDraft((d) => ({ ...d, poll: undefined, attachments: [...d.attachments, ...added] }));
      for (const a of added) if (a.file) upload(a.key, a.file);
    },
    retry: (key) => {
      const a = draft.attachments.find((x) => x.key === key);
      if (a?.file) upload(key, a.file);
      else if (a?.id !== undefined) reread(key, a.id);
    },
    describe: (key, description) => {
      update(key, { description });
    },
    remove: (key) => {
      setDraft((d) => ({ ...d, attachments: d.attachments.filter((a) => a.key !== key) }));
    },
    submit: () => {
      if (phase.kind !== "gone") {
        send(draft);
        return;
      }
      // The draft gone is let go: what is written is posted now as a post of its own, under a key of its own.
      const fresh: Draft = {
        ...draft,
        saved: undefined,
        stored: undefined,
        scheduledAt: undefined,
        failure: undefined,
        key: crypto.randomUUID(),
      };
      setDraft(fresh);
      send(fresh);
    },
    keep: () => {
      if (phase.kind === "posting" || draft.target.kind === "edit" || boardOf(draft.target) !== undefined) return;
      setPhase({ kind: "posting" });
      onWay.current = draft;
      store(draft, true).then(() => {
        kept(draft);
      }, refused(draft));
    },
    reset: (next) => {
      setDraft(next);
      setFrom(next);
      setPhase({ kind: "editing" });
      setChecked(false);
    },
    sending: () => onWay.current,
    refuse: (d, e) => {
      setDraft(d);
      say(d, e);
    },
  };
}
