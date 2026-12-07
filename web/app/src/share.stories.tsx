// SPDX-License-Identifier: AGPL-3.0-only

// The share page at /share (#3902), which another site's share button, a bookmarklet or an app opens, usually in a
// popup, to open the composer filled from its query; and /intent (#3917), which opens it replying to a post, or looks
// an account up to follow. Not built yet: the arrangement the decider picked (`popup`), in grays, in the states of the
// page. A bare page outside the app's frame, one column in the page's middle at every width: the server's mark, the
// state as the heading, one quiet line under it, then one primary full-width button and the secondaries under it.
// The composer is the app's own, on the fake server; a post to reply to that was not found is said by a line the page
// hands the composer, over its text. The page is drawn from the design system's parts with sample words.

import { AppDataProvider, createAppData, defaultComposeSettings } from "@my/app-data";
import { ComposeLayer, emptyComposeDraft, type ComposeTarget } from "@my/app-features";
import { Button, FormActions, FormHead, FormPage, FormText, MenuSheet, ServerMark, Stack } from "@my/design-system";
import { createFakeApi, fakeHost, fakeOrigin } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, useState } from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { useNarrowViewport } from "./shell/viewport";

/**
 * A state of the page: the post to reply to looked up; the composer open over it; open without the post, which was
 * not found; posted; posted, and the window refused to close; the composer left without posting; and, for
 * /intent?follow=, the account to follow not found.
 */
type ShareState = "looking-up" | "composing" | "not-found" | "posted" | "close-refused" | "left" | "account-not-found";

// Placeholders of the copy role's words.
const words = {
  title: `Share to ${fakeHost}`,
  lookingUp: "Looking up the post to reply to…",
  notFound: "The post to reply to was not found. This post will not be a reply.",
  postedTitle: "Posted",
  postedWhere: "Your post is on your profile and in your home timeline.",
  closeYourself: "This window cannot close itself: close it in your browser.",
  leftTitle: "Not posted",
  leftKept: "What you wrote is kept. You can go back to it.",
  accountTitle: "Account not found",
  accountNotFound: "No account @kai@far.example was found. It may have moved, or its server may not answer.",
  close: "Close window",
  home: "Go to home",
  back: "Back to your post",
  search: "Search",
};

const wordmark = { light: wordmarkLight, dark: wordmarkDark };

/** The body the query builds: the title, the text, and the URL on its own line at the end. */
const shared = "Walking the old canal path\n\nNotes from a morning on the towpath.\nhttps://blog.example/canal-walk";

const noop = () => undefined;

/** What the page shows in a state: its heading, the quiet lines under it, and its buttons, the first the primary. */
function says(state: ShareState): { title: string; lines: string[]; actions: string[] } {
  switch (state) {
    case "looking-up":
      return { title: words.title, lines: [words.lookingUp], actions: [] };
    case "composing":
    case "not-found":
      return { title: words.title, lines: [], actions: [] };
    case "posted":
      return { title: words.postedTitle, lines: [words.postedWhere], actions: [words.close, words.home] };
    case "close-refused":
      return { title: words.postedTitle, lines: [words.postedWhere, words.closeYourself], actions: [words.home] };
    case "left":
      return { title: words.leftTitle, lines: [words.leftKept], actions: [words.back, words.home, words.close] };
    case "account-not-found":
      return { title: words.accountTitle, lines: [words.accountNotFound], actions: [words.search, words.home] };
  }
}

/** The page: one column in the page's middle at every width, the server's mark right over the heading. */
function SharePage({ state, onBack }: { state: ShareState; onBack: () => void }) {
  const { title, lines, actions } = says(state);
  return (
    <FormPage wordmark={wordmark}>
      <Stack gap="form-page-gap">
        <ServerMark server={{ name: fakeHost }} wordmark={wordmark} size="line" />
        <FormHead title={title}>
          {lines.map((line) => (
            <FormText key={line} muted role="status">
              {line}
            </FormText>
          ))}
        </FormHead>
      </Stack>
      {actions.length > 0 && (
        <FormActions>
          {actions.map((label, i) => (
            <Button key={label} kind={i === 0 ? "primary" : "secondary"} onPress={label === words.back ? onBack : noop}>
              {label}
            </Button>
          ))}
        </FormActions>
      )}
    </FormPage>
  );
}

/** Grays only while the arrangement is settled: the whole page, the composer over it too. */
function useGrays() {
  useEffect(() => {
    const root = document.documentElement;
    const before = root.style.filter;
    root.style.filter = "grayscale(1)";
    return () => {
      root.style.filter = before;
    };
  }, []);
}

function Share({ initial }: { initial: ShareState }) {
  useGrays();
  const narrow = useNarrowViewport();
  const [state, setState] = useState(initial);
  const [data] = useState(() => {
    const fake = createFakeApi({});
    return createAppData(createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: fake.serve }));
  });
  const notFound = initial === "not-found";
  const open = state === "composing" || state === "not-found";
  const target: ComposeTarget = { kind: "new" };
  return (
    <AppDataProvider data={data}>
      <MenuSheet sheet={narrow}>
        <SharePage
          state={state}
          onBack={() => {
            setState(notFound ? "not-found" : "composing");
          }}
        />
        <ComposeLayer
          target={open ? target : undefined}
          initial={{ ...emptyComposeDraft(target, defaultComposeSettings, "share"), text: shared }}
          note={notFound ? words.notFound : undefined}
          onOpen={noop}
          onClose={() => {
            setState("left");
          }}
          phone="screen"
          pickerSheet={narrow}
        />
      </MenuSheet>
    </AppDataProvider>
  );
}

const stateOf = (parameters: StoryContext["parameters"]): ShareState =>
  (parameters as { share?: ShareState }).share ?? "composing";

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
/** Posted, in a tab the browser did not let the page close. */
export const CloseRefused: Story = { parameters: { share: "close-refused" } };
/** The composer left without posting: what was written is kept; back to it, home, or close. */
export const Left: Story = { parameters: { share: "left" } };
/** /intent?follow= (#3917): the account to follow was not found; search, or home. */
export const AccountNotFound: Story = { parameters: { share: "account-not-found" } };
