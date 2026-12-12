// SPDX-License-Identifier: AGPL-3.0-only

// The landing page, at / for a visitor without a session (shell/landing.tsx), on the fake server (app.samples.tsx), in
// the states of the page: a server open to anyone, one whose new accounts wait for a moderator, one that takes them
// with an invite alone, one closed to them; the hero in each of its shapes (a wide picture as the banner on a server
// with everything on, a picture beside the introduction, no picture); a small server, with nothing but what every
// server has; the page a signed-in reader opens at /landing; a server that names a contact and has no rules; a name and
// a summary that run long; and the page in Japanese.

import { fakeHost } from "@my/e2e/fake";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { VisitorPart, type Fake } from "./app.samples";
import { Landing } from "./shell/landing";

type Args = { server?: Fake["server"]; signedIn?: boolean };

/** A server that federates, as most do, and says who runs it. */
const usual: Fake["server"] = { federation: "both", about: { says: "full" } };

/** A server with everything on, which publishes its costs, its income and this month's meter. */
const full: Fake["server"] = {
  ...usual,
  logo: true,
  registrations: "approval",
  push: true,
  search: { posts: true },
  translation: { provider: "answers" },
  supporters: {},
  finance: { costs: "totals", income: "totals", meter: "amounts" },
};

const meta = {
  title: "Landing",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  args: { server: usual },
  render: ({ server, signedIn }: Args, { id }) => (
    <VisitorPart key={id} server={server}>
      <Landing serverName={fakeHost} signedIn={signedIn} />
    </VisitorPart>
  ),
} satisfies Meta<Args>;
export default meta;

type Story = StoryObj<typeof meta>;

/** Open to anyone: Create an account, with nothing more to say. */
export const Open: Story = {};
/** Opened by a signed-in reader, at /landing: the bar leads home in place of Sign in and Join. */
export const SignedIn: Story = { args: { signedIn: true } };
/** New accounts wait for a moderator: the line under Create an account says so. */
export const Approval: Story = { args: { server: { ...usual, registrations: "approval" } } };
/** Invite only: Create an account with an invite is the primary action. */
export const Invite: Story = { args: { server: { ...usual, registrations: "invite" } } };
/** Closed to new accounts: it says so, Sign in is the bar's primary action, and the band at the end asks nothing. */
export const Closed: Story = { args: { server: { ...usual, registrations: "closed" } } };
/** A wide picture as the banner over the introduction, on a server with everything on. */
export const Wide: Story = { args: { server: { ...full, thumbnail: true } } };
/** A picture that is not wide stands beside the introduction, at its own shape. */
export const Beside: Story = { args: { server: { ...full, thumbnail: "landscape" } } };
/** No picture: the introduction on a raised band, beside a glimpse of sample posts. */
export const Plain: Story = { args: { server: { ...full, logo: false } } };
/**
 * A small server: no voice chat rooms, events for some only, no supporters, the explanation of the fediverse and the
 * counts hidden, no timeline shown to everyone, and neither rules nor a contact, so the footer links the about page.
 */
export const Small: Story = {
  args: {
    server: {
      voiceOff: true,
      eventCreators: "permitted",
      publicCounts: false,
      landing: { fediverseExplanation: false },
      timelines: { local: "signed_in", federated: "signed_in" },
      about: { rules: false },
    },
  },
};
/** A server that names its contact and has no rules: the contact is the scene's card, the menu on its corner. */
export const ContactNoRules: Story = { args: { server: { ...usual, about: { says: "full", rules: false } } } };
/** A name and a summary that run long wrap in the introduction, and the name is cut in the bar. */
export const Long: Story = { args: { server: { ...usual, longName: true, longSummary: true, thumbnail: true } } };
/** In Japanese, on the server with everything on. */
export const Japanese: Story = { args: { server: { ...full, thumbnail: true } }, globals: { locale: "ja" } };
