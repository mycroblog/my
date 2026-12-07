// SPDX-License-Identifier: AGPL-3.0-only

// The share page at /share (routes/share.tsx), which another site's share button, a bookmarklet or an app opens,
// usually in a popup, to open the composer filled from its query; and /intent (routes/intent.tsx), which opens it
// replying to a post, or looks an account up to follow. The page in its states (shell/share.tsx), as no address but
// the first leads to them: a bare page outside the app's frame, one column in the page's middle at every width, the
// server's mark, the state as the heading, one quiet line under it, then one primary full-width button and the
// secondaries under it. The composer is the app's own, on the fake server; a post to reply to that was not found is
// said by a line the page hands the composer, over its text.

import { AppDataProvider, createAppData, defaultComposeSettings } from "@my/app-data";
import { ComposeLayer, filledComposeDraft, type ComposeTarget } from "@my/app-features";
import { MenuSheet } from "@my/design-system";
import { createFakeApi, fakeHost, fakeOrigin } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { useStrings } from "./locale";
import { SharePage, type ShareState } from "./shell/share";
import { useNarrowViewport } from "./shell/viewport";

/**
 * A state of the story: the post to reply to looked up; the composer open over the page; open without the post, which
 * was not found; posted; saved as a draft or scheduled; posted, and the window refused to close; the composer left
 * without posting; and, for /intent?follow=, the account to follow looked up, and not found.
 */
type Shown =
  | "looking-up"
  | "composing"
  | "not-found"
  | "posted"
  | "saved"
  | "close-refused"
  | "left"
  | "follow-looking-up"
  | "account-not-found";

/** The body the query builds: the title, the text, and the URL on its own line at the end. */
const shared = "Walking the old canal path\nNotes from a morning on the towpath.\nhttps://blog.example/canal-walk";

/** The account an intent to follow names. */
const account = "kai@far.example";

const noop = () => undefined;

/** The page's state for a story's. */
const pageState = (shown: Shown): ShareState => {
  switch (shown) {
    case "looking-up":
      return { kind: "looking-up", answer: "reply" };
    case "composing":
    case "not-found":
      return { kind: "composing", as: "new" };
    case "posted":
    case "saved":
    case "left":
      return { kind: shown, refused: false };
    case "close-refused":
      return { kind: "posted", refused: true };
    case "follow-looking-up":
    case "account-not-found":
      return { kind: shown, account };
  }
};

function Share({ initial }: { initial: Shown }) {
  const t = useStrings();
  const narrow = useNarrowViewport();
  const [shown, setShown] = useState(initial);
  const [data] = useState(() => {
    const fake = createFakeApi({});
    return createAppData(createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: fake.serve }));
  });
  // The post to reply to was not found: the composer opens as a new post, and says so.
  const notFound = initial === "not-found";
  const open = shown === "composing" || shown === "not-found";
  const target: ComposeTarget = { kind: "new" };
  return (
    <AppDataProvider data={data}>
      <MenuSheet sheet={narrow}>
        <SharePage
          state={pageState(shown)}
          instance={undefined}
          serverName={fakeHost}
          onHome={noop}
          onClose={noop}
          onSearch={noop}
          onBack={() => {
            setShown(notFound ? "not-found" : "composing");
          }}
        />
        <ComposeLayer
          target={open ? target : undefined}
          initial={filledComposeDraft(target, { text: shared }, defaultComposeSettings, "share")}
          note={notFound ? t("app.share_not_found", { kind: "reply" }) : undefined}
          onOpen={noop}
          onClose={() => {
            setShown("left");
          }}
          phone="screen"
          pickerSheet={narrow}
        />
      </MenuSheet>
    </AppDataProvider>
  );
}

const stateOf = (parameters: StoryContext["parameters"]): Shown =>
  (parameters as { share?: Shown }).share ?? "composing";

const meta = {
  title: "Share",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  render: (_, { id, parameters }) => <Share key={id} initial={stateOf(parameters)} />,
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** A `replyUri` in the query: the server looks the post up, usually under a second. */
export const LookingUp: Story = { parameters: { share: "looking-up" } };
/** The composer open over the page, filled from the title, the text and the URL. */
export const Composing: Story = { parameters: { share: "composing" } };
/** The post to reply to was not found: the composer opens without it, and says so over its text. */
export const NotFound: Story = { parameters: { share: "not-found" } };
/** Posted: where the post went; close the window, or home. */
export const Posted: Story = { parameters: { share: "posted" } };
/** Saved as a draft or scheduled: where to find it; close the window, or home. */
export const Saved: Story = { parameters: { share: "saved" } };
/** Posted, in a tab the browser did not let the page close. */
export const CloseRefused: Story = { parameters: { share: "close-refused" } };
/** The composer left without posting: what was written is kept; back to it, home, or close. */
export const Left: Story = { parameters: { share: "left" } };
/** /intent?follow=: the account to follow looked up on its server. */
export const FollowLookingUp: Story = { parameters: { share: "follow-looking-up" } };
/** /intent?follow=: the account to follow was not found; search, or home. */
export const AccountNotFound: Story = { parameters: { share: "account-not-found" } };
