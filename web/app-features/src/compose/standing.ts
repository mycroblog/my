// SPDX-License-Identifier: AGPL-3.0-only

// What the composer over the screen (layer.tsx) and the composer kept on the screen (on-screen.tsx, ADR-0110 §11)
// share on a page: the drafts left by accident, so that a post written in one is in the other when it opens, and the
// way from each to the other. The layer outlives the screens, so the notices are its own: the composer kept on the
// screen tells it how a post left, and has it open the drafts; the layer, and the app's New post, give the composer
// kept on the screen the caret where one stands, and what the page keeps for it. A post still on its way when the
// composer kept on the screen went is the page's, apart from the drafts: no post to write, nor to keep, until its
// answer is here. No React here.

import { KeptDrafts, type KeptWrites } from "./kept";
import { targetKey, type Draft } from "./model";
import type { Answer } from "./use-composer";

/** The drafts left by accident, by their target's key, with their writes on the server in order. */
export const kept = new KeptDrafts();

/**
 * Lets go of a post that went out of a composer (posted, or kept on the server): here, and the server draft saved of
 * it while it was written. A draft the page keeps of another post for the same target stays.
 */
export function letGo(draft: Draft, writes: KeptWrites): void {
  const key = targetKey(draft.target);
  const other = kept.get(key);
  kept.settle(draft, writes);
  if (other !== undefined && other.key !== draft.key) kept.set(key, other);
}

/** What a composer that shows the post on its way hears: its answer, and the draft as it was sent. */
type Hears = (answer: Answer, draft: Draft) => void;

let flight: { readonly draft: Draft; readonly shown: Set<Hears> } | undefined;

/**
 * The page's new post on its way: the composer kept on the screen went while it was sent. Every composer of the new
 * post opens with it, being sent, so that it is posted once.
 */
export const flying = (): Draft | undefined => flight?.draft;

/** The composer kept on the screen went while `draft` was sent: the post goes on, as the page's. */
export function fly(draft: Draft): void {
  const key = targetKey(draft.target);
  // What the page kept of it before is no post to write while it is on its way.
  if (kept.get(key)?.key === draft.key) kept.delete(key);
  flight = { draft, shown: new Set() };
}

/** A composer shows the post on its way, which it opened with, and hears its answer; returns the call that ends it. */
export function showFlight(draft: Draft, hears: Hears): () => void {
  const now = flight;
  if (now?.draft !== draft) return () => undefined;
  now.shown.add(hears);
  return () => {
    now.shown.delete(hears);
  };
}

/**
 * The answer of the post on its way is here: it is on its way no longer, and the composers that show it hear the
 * answer; whether one did.
 */
export function land(draft: Draft, answer: Answer): boolean {
  const now = flight;
  if (now?.draft.key !== draft.key) return false;
  flight = undefined;
  for (const hears of now.shown) hears(answer, draft);
  return now.shown.size > 0;
}

/** What the composer kept on the screen has the layer do. */
export type LayerService = {
  /**
   * A post was discarded from the composer kept on the screen (Escape, Discard the post): the layer does with it what
   * it does with one its own composer was closed with.
   */
  readonly closed: (draft: Draft) => void;
  /**
   * A post went from further down the timeline, out of sight (true): the layer says so for a moment, or, `stays`, until
   * told otherwise (a story's specimen). The reader has reached it (false): it says so no longer. `show` shows the
   * post, in place of the way to the timeline's head.
   */
  readonly sent: (outOfSight: boolean, stays?: boolean, show?: () => void) => void;
  /** Opens the reader's drafts and scheduled posts over the screen. */
  readonly drafts: () => void;
  /** Opens the reader's draft of `id` in the composer over the screen (the newer one, saved elsewhere). */
  readonly draft: (id: string) => void;
};

let layer: LayerService | undefined;

/** The layer over the screen serves the composer kept on the screen while it is there; returns the call that ends it. */
export function serveStanding(service: LayerService): () => void {
  layer = service;
  return () => {
    if (layer === service) layer = undefined;
  };
}

/** The layer over the screen, while there is one. */
export const standingLayer = (): LayerService | undefined => layer;

/** The composer kept on the screen, as the layer and the app reach it. */
export type Standing = {
  /** Takes the caret at its text's end; with nothing written, it takes the new post the page keeps. */
  readonly take: () => void;
  /** The page keeps a new post since it stood: with nothing written, it takes it, without the caret. */
  readonly offer: () => void;
  /** The page has a post on its way since it stood: with nothing written, it holds it, as being sent. */
  readonly hold: () => void;
  /**
   * Takes `draft` (a discarded post, by Undo) with the caret; what was written since is kept as a post left by
   * accident.
   */
  readonly bring: (draft: Draft) => void;
};

let standing: Standing | undefined;

/** A composer is kept on the screen; returns the call that ends it. */
export function stand(composer: Standing): () => void {
  standing = composer;
  return () => {
    if (standing === composer) standing = undefined;
  };
}

/** The composer kept on the screen, while one stands. */
export const standingComposer = (): Standing | undefined => standing;

/**
 * Gives the composer kept on the screen the caret, at its text's end; whether one stands. Where none does, the app
 * opens the composer over the screen.
 */
export function giveComposerCaret(): boolean {
  if (standing === undefined) return false;
  standing.take();
  return true;
}
