// SPDX-License-Identifier: AGPL-3.0-only

// The screen of a post the automated review refused (#4390), for its tests on either DOM simulation: drawn alone on a
// fake server, and its two fields.

import type { FakeOptions } from "@my/e2e/fake";
import type { UserEvent } from "@testing-library/user-event";
import { RefusedPostScreen } from "../settings/refused-post";
import { drawnPart, main, serverOf, type Drawn } from "./account-status";
import type { FakeData } from "./feature";

/** The decision that refused the post. */
export const refusedDecision = "01JREVIEWDECISION000000000";

/** Draws the screen on a server of `options`, once `stage` scripted what it answers. */
export function drawnRefused(
  options: FakeOptions = {},
  stage: (fake: FakeData["fake"]) => void = () => undefined,
): Promise<Drawn> {
  const on = serverOf(options);
  stage(on.fake);
  return drawnPart(on, (told) => (
    <RefusedPostScreen
      id={refusedDecision}
      onBack={() => told.push("back")}
      onUnsaved={(unsaved) => told.push(`unsaved:${String(unsaved)}`)}
    />
  ));
}

/** The field of the post's text, once the form shows. */
export const postField = () => main().findByRole<HTMLTextAreaElement>("textbox", { name: "Text of the post" });

/** The field of what the moderators should know. */
export const commentField = () =>
  main().getByRole<HTMLTextAreaElement>("textbox", { name: "What the moderators should know (optional)" });

/** Writes `text` in `field`, as one paste. */
export async function writeIn(user: UserEvent, field: HTMLElement, text: string): Promise<void> {
  await user.click(field);
  await user.paste(text);
}
