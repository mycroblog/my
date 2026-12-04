// SPDX-License-Identifier: AGPL-3.0-only

// The instance theme (FR-605, ADR-0059), on the fake server (app.samples.tsx) as its administrator (hana) reads it:
// the theme's screen with no draft and nothing published, with a draft not published yet, with it published after an
// earlier one (so that it can be restored), and with overrides an upgrade left without effect; the draft's form, from
// the defaults and from the draft, and after a theme file was loaded into it (with tokens this server does not know,
// and a file that is no theme); loading and failing. What follows a press (a pair under its minimum refused before
// sending, a value the server refused, published, the preview over the screens) is the route tests'; the draft's
// form with a pair under its minimum is a story, and Save's refusal of it a script's shot.

import { color } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { waitFor } from "storybook/test";
import { screen, screenMeta, type Fake } from "./app.samples";

const meta = {
  title: "Administration/Theme",
  ...screenMeta,
  parameters: { ...screenMeta.parameters, ...screen({ at: "/admin/theme", viewer: "hana" }) },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The screen at `at` as the scenario's administrator reads it. */
const at = (path: string, more: Omit<Fake, "at"> = {}) => screen({ at: path, viewer: "hana", ...more });

/** Loads a file named `name` that holds `text` into the draft's form, as the file picker of its top section does. */
const loadFile =
  (name: string, text: string): NonNullable<Story["play"]> =>
  async ({ canvasElement }) => {
    const input = await waitFor(
      () => {
        const found = canvasElement.querySelector<HTMLInputElement>('input[type="file"]');
        if (found === null) throw new Error("the draft's form has no file field yet");
        return found;
      },
      { timeout: 5000 },
    );
    const files = new DataTransfer();
    files.items.add(new File([text], name, { type: "application/json" }));
    input.files = files.files;
    input.dispatchEvent(new Event("change", { bubbles: true }));
  };

/** No draft saved and nothing published: the default theme, and Start a draft. */
export const Default: Story = { parameters: at("/admin/theme") };
/** A draft saved and not published: Publish, Preview, Edit the draft and Export; the default theme in effect. */
export const Drafted: Story = { parameters: at("/admin/theme", { server: { theme: { draft: true } } }) };
/** The draft published after an earlier theme: the draft the same as the theme in effect, which can be restored. */
export const Published: Story = { parameters: at("/admin/theme", { server: { theme: { published: true } } }) };
/** The draft holds an override an upgrade left without effect, which the next save drops. */
export const Stale: Story = { parameters: at("/admin/theme", { server: { theme: { stale: true } } }) };
export const Loading: Story = { parameters: at("/admin/theme", { state: "loading" }) };
export const Failed: Story = { parameters: at("/admin/theme", { state: "error" }) };

/** The draft's form from the defaults: every color with its pairs' contrast in light and dark, and the other tokens. */
export const DraftDefault: Story = { parameters: at("/admin/theme/draft") };
/** The draft's form from the draft: a darker accent text in light, and rounder controls. */
export const Draft: Story = { parameters: at("/admin/theme/draft", { server: { theme: { draft: true } } }) };
/**
 * The draft's form with Accent text in light under its minimum on the page: its pair is marked, which Save refuses
 * before sending (shot by a script that presses Save).
 */
export const DraftBelow: Story = { parameters: at("/admin/theme/draft", { server: { theme: { low: true } } }) };
export const DraftLoading: Story = { parameters: at("/admin/theme/draft", { state: "loading" }) };

/**
 * The draft's form after a theme file from a server of another version was loaded: its tokens fill the form, unsaved
 * (leaving asks first), and the two it names that this server does not know are left out and listed under the file.
 */
export const DraftLoaded: Story = {
  parameters: at("/admin/theme/draft", { server: { theme: { draft: true } } }),
  play: loadFile(
    "harbor-theme.json",
    JSON.stringify({
      tokens: [
        { token: "color-accent-text", ...color.text },
        { token: "color-quote-bar", ...color["muted-text"] },
        { token: "radius-control", value: "0.25rem" },
        { token: "color-link", ...color.text },
        { token: "radius-card", value: "1rem" },
      ],
    }),
  ),
};
/** The draft's form after a file that is no theme was picked: it is refused under the field, the form as it was. */
export const DraftRefusedFile: Story = {
  parameters: at("/admin/theme/draft", { server: { theme: { draft: true } } }),
  play: loadFile("notes.json", JSON.stringify({ title: "Not a theme" })),
};
