// SPDX-License-Identifier: AGPL-3.0-only

// What the composer over the screen (layer.tsx) and the composer kept on the screen (on-screen.tsx, ADR-0110 §11)
// share on a page: the drafts left by accident, so that a post written in one is in the other when it opens, and the
// way from each to the other. The layer outlives the screens, so the notices are its own: the composer kept on the
// screen tells it how a post left, and has it open the drafts; the layer, and the app's New post, give the composer
// kept on the screen the caret where one stands. No React here.

import { KeptDrafts } from "./kept";
import type { Draft } from "./model";

/** The drafts left by accident, by their target's key, with their writes on the server in order. */
export const kept = new KeptDrafts();

/** What the composer kept on the screen has the layer do. */
export type LayerService = {
  /**
   * A post was discarded from the composer kept on the screen (Escape, Discard the post): the layer does with it what
   * it does with one its own composer was closed with.
   */
  readonly closed: (draft: Draft) => void;
  /**
   * A post went from further down the timeline, out of sight (true): the layer says so for a moment, or, `stays`, until
   * told otherwise (a story's specimen). The reader has reached it (false): it says so no longer.
   */
  readonly sent: (outOfSight: boolean, stays?: boolean) => void;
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
  /** Takes the caret at its text's end, with the draft kept for a new post where one is. */
  readonly take: () => void;
  /** A post it sent before it was left, and `draft` it was, has been posted since. */
  readonly landed: (draft: Draft) => void;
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
 * Gives the composer kept on the screen the caret, at its text's end, with the draft kept for a new post where one is
 * (a discarded post brought back by Undo); whether one stands. Where none does, the app opens the composer over the
 * screen.
 */
export function giveComposerCaret(): boolean {
  if (standing === undefined) return false;
  standing.take();
  return true;
}
