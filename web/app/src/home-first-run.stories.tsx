// SPDX-License-Identifier: AGPL-3.0-only

// What a new account sees on Home when there is nothing to read (#3992), as the decider picked (`home-first-run`,
// doors), on the fake server (app.samples.tsx): the placeholder's centred state, its glyph on its disc over one muted
// sentence, over the ways to start, the one to take first on the accent's fill. In the cases of the issue: Ren, who
// follows no one, on a server that suggests people; on one that suggests no one (or whose suggestions failed); Hana on
// her one-person server; Ren following Layla, who has not posted yet; and Ren following Yuki, whose post Ren has read to
// the end. Each case leads on only by what the server offers (features' timeline/home.tsx).

import { scenario, type FakeOptions } from "@my/e2e/fake";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, screenMeta } from "./app.samples";

/** Two posts of the server's people, Yuki's and Sam's, which the timelines show and order the suggestions by. */
const posts = [
  { key: "bread", author: "yuki", text: "Bread at ten on Saturday", language: "en", visibility: "public" },
  {
    key: "sunset",
    author: "sam",
    text: "The sunset over the bay tonight was something else.",
    language: "en",
    visibility: "public",
  },
] as const;

/** The server of the scenario's people with those posts, where `follows` are the reader's follows. */
const server = (follows: readonly { follower: string; followee: string }[] = []): FakeOptions => ({
  seed: { people: scenario.people, follows, posts },
});

const meta = {
  title: "Home first run",
  ...screenMeta,
  parameters: { ...screenMeta.parameters, ...screen({ at: "/", viewer: "ren", server: server() }) },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Following no one, on a server that suggests people: Find people leads, then the timelines and a first post. */
export const Suggested: Story = {};
/** Following no one, on a server that suggests no one, or whose suggestions failed: the local timeline leads. */
export const NoSuggestions: Story = {
  parameters: screen({ at: "/", viewer: "ren", server: server(), state: "empty" }),
};
/** Following no one on a one-person server: writing a first post leads, then a search for someone known. */
export const SingleUser: Story = {
  parameters: screen({ at: "/", viewer: "hana", server: { singleUser: true, seed: { people: scenario.people } } }),
};
/** Following people who have not posted yet: Find people leads, for more to follow. */
export const FollowingEmpty: Story = {
  parameters: screen({ at: "/", viewer: "ren", server: server([{ follower: "ren", followee: "layla" }]) }),
};
/** Read to the end of a short home timeline: its posts, then the ways to go on. */
export const ReadToEnd: Story = {
  parameters: screen({ at: "/", viewer: "ren", server: server([{ follower: "ren", followee: "yuki" }]) }),
};
