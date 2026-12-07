// SPDX-License-Identifier: AGPL-3.0-only

// The share page at /share (#3902), which another site's share button, a bookmarklet or an app opens, usually in a
// popup, to open the composer filled from its query. Not built yet: three arrangements of the page around the
// composer, in grays, for the decider's pick (`share-page`), each in the states of the page. The composer is the
// app's own, on the fake server; the page around it is drawn from the design system's parts with sample words.
//
// - screen: a screen of its own inside the app's frame (rail, sidebar, dock, the column around), which marks no place.
// - popup: a bare page outside the frame, as the sign-in's, its server's mark at the top, fit for a small popup.
// - home: no screen of its own; the composer opens over the home timeline in the frame, and the page's lines stand at
//   the top of the timeline.
//
// The same page answers /intent (#3917): `/intent?reply=` opens it replying to the post, and `/intent?follow=` looks
// an account up, as the share page looks a post up, and replaces itself with its profile; when no account is found,
// each arrangement says so in its own frame, with search and home as ways on.

import { AppDataProvider, createAppData, defaultComposeSettings } from "@my/app-data";
import { ComposeLayer, emptyComposeDraft, type ComposeTarget } from "@my/app-features";
import {
  Avatar,
  Button,
  Byline,
  Entry,
  FeedNotice,
  FormActions,
  FormHead,
  FormPage,
  FormText,
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  MenuSheet,
  NavItem,
  NavList,
  Row,
  ScreenStack,
  SectionLine,
  SectionList,
  Stamp,
  TextButton,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import { Options } from "@my/devtools/options";
import { createFakeApi, fakeHost, fakeOrigin } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, useState, type ReactNode } from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { useNarrowViewport } from "./shell/viewport";

/**
 * A state of the page: the post to reply to looked up; the composer open over it; open without the post, which was
 * not found; posted; posted, and the window refused to close; the composer left without posting; and, for /intent?follow=, the
 * account to follow not found.
 */
type ShareState = "looking-up" | "composing" | "not-found" | "posted" | "close-refused" | "left" | "account-not-found";

// Placeholders of the copy role's words.
const words = {
  title: `Share to ${fakeHost}`,
  lookingUp: "Looking up the post to reply to…",
  notFound: "The post to reply to was not found. You can post without it.",
  posted: "Posted.",
  closeRefused: "Posted. This window cannot close itself: close it in your browser.",
  closeYourself: "This window cannot close itself: close it in your browser.",
  left: "Not posted.",
  postedTitle: "Posted",
  leftTitle: "Not posted",
  close: "Close window",
  home: "Go to home",
  again: "Write it again",
  accountTitle: "Account not found",
  accountNotFound: "No account @kai@far.example was found. It may have moved, or its server may not answer.",
  search: "Search",
};

/** The body the query builds: the title, the text, and the URL on its own line at the end. */
const shared = "Walking the old canal path\n\nNotes from a morning on the towpath.\nhttps://blog.example/canal-walk";

const noop = () => undefined;

// --- The app's frame, as the shell draws it, with sample places -------------------------------------------------

const places = [
  { href: "/", icon: "home", label: "Home" },
  { href: "/local", icon: "local", label: "Local" },
  { href: "/notifications", icon: "notifications", label: "Notifications" },
  { href: "/search", icon: "search", label: "Search" },
] as const;

function PlaceItems({ home }: { home: boolean }) {
  return (
    <NavList>
      {places.map((p) => (
        <NavItem key={p.href} href={p.href} icon={p.icon} label={p.label} current={home && p.href === "/"} />
      ))}
    </NavList>
  );
}

/** The frame around `children`; `home` marks Home as where the reader is. */
function AppFrame({ home, children }: { home: boolean; children: ReactNode }) {
  return (
    <Frame>
      <FrameSide label="Navigation">
        <FrameMark href="/" label={fakeHost} light={wordmarkLight} dark={wordmarkDark} />
        <FrameAction icon="compose" label="New post" onPress={noop} />
        <PlaceItems home={home} />
      </FrameSide>
      <FrameMain>{children}</FrameMain>
      <FrameAside label="Server activity">
        <FrameSection id="around-announcements" icon="announcements" href="/announcements" heading="Announcements">
          <SectionList>
            <SectionLine href="/announcements/1" title="Scheduled maintenance on Sunday" caption="2h ago" />
          </SectionList>
        </FrameSection>
        <FrameSection id="around-events" icon="events" href="/events" heading="Upcoming events">
          <SectionList>
            <SectionLine href="/events/1" title="Fediverse meetup in Tokyo" caption="Sat, Dec 12, 19:00" />
          </SectionList>
        </FrameSection>
      </FrameAside>
      <FrameDock label="Navigation" tabs={<PlaceItems home={home} />} />
    </Frame>
  );
}

// --- screen: a screen of its own in the frame ---------------------------------------------------------------------

/** What the screen says in a state, and its buttons: the first the primary. */
function says(state: ShareState): { line?: string; alert?: boolean; actions: { label: string; primary?: boolean }[] } {
  switch (state) {
    case "looking-up":
      return { line: words.lookingUp, actions: [] };
    case "composing":
      return { actions: [] };
    case "not-found":
      return { line: words.notFound, alert: true, actions: [] };
    case "posted":
      return { line: words.posted, actions: [{ label: words.close, primary: true }, { label: words.home }] };
    case "close-refused":
      return { line: words.closeRefused, actions: [{ label: words.home, primary: true }] };
    case "left":
      return { line: words.left, actions: [{ label: words.again, primary: true }, { label: words.close }] };
    case "account-not-found":
      return {
        line: words.accountNotFound,
        alert: true,
        actions: [{ label: words.search, primary: true }, { label: words.home }],
      };
  }
}

function OwnScreen({ state, onAgain }: { state: ShareState; onAgain: () => void }) {
  const { line, alert, actions } = says(state);
  return (
    <AppFrame home={false}>
      <ScreenStack busy={state === "looking-up"}>
        {line !== undefined && (
          <FeedNotice lead alert={alert}>
            {line}
          </FeedNotice>
        )}
        {actions.length > 0 && (
          <Row wrap gap="screen-row-gap">
            {actions.map((a) => (
              <Button
                key={a.label}
                kind={a.primary ? "primary" : "secondary"}
                onPress={a.label === words.again ? onAgain : noop}
              >
                {a.label}
              </Button>
            ))}
          </Row>
        )}
      </ScreenStack>
    </AppFrame>
  );
}

// --- popup: a bare page outside the frame -------------------------------------------------------------------------

function Popup({ state, onAgain }: { state: ShareState; onAgain: () => void }) {
  const { actions } = says(state);
  // The page's title says the outcome once there is one; the line under it, what the reader may need to do.
  const [title, line] =
    state === "posted"
      ? [words.postedTitle, undefined]
      : state === "close-refused"
        ? [words.postedTitle, words.closeYourself]
        : state === "left"
          ? [words.leftTitle, undefined]
          : state === "looking-up"
            ? [words.title, words.lookingUp]
            : state === "not-found"
              ? [words.title, words.notFound]
              : state === "account-not-found"
                ? [words.accountTitle, words.accountNotFound]
                : [words.title, undefined];
  return (
    <FormPage server={{ name: fakeHost }} wordmark={{ light: wordmarkLight, dark: wordmarkDark }}>
      <FormHead title={title}>
        {line !== undefined && (
          <FormText muted role="status">
            {line}
          </FormText>
        )}
      </FormHead>
      {actions.length > 0 && (
        <FormActions>
          {actions.map((a) => (
            <Button
              key={a.label}
              kind={a.primary ? "primary" : "secondary"}
              onPress={a.label === words.again ? onAgain : noop}
            >
              {a.label}
            </Button>
          ))}
        </FormActions>
      )}
    </FormPage>
  );
}

// --- home: the home timeline behind the composer -------------------------------------------------------------------

const posts = [
  {
    name: "Mika",
    handle: "@mika@my.example",
    avatar: images.dusk,
    text: "The sunset over the bay tonight was something else.",
  },
  {
    name: "Ren",
    handle: "@ren@my.example",
    avatar: images.snow,
    text: "v0.2 is out: quotes, polls and the new composer.",
  },
  {
    name: "Sora",
    handle: "@sora@my.example",
    avatar: images.logo,
    text: "The voice room for the meetup opens at 19:00.",
  },
];

function Timeline({ own }: { own: boolean }) {
  const shown = own
    ? [{ name: "Yuki", handle: "@yuki@my.example", avatar: images.snow, text: shared }, ...posts]
    : posts;
  return (
    <div className="grid gap-feed">
      {shown.map((p, i) => (
        <Entry key={p.handle} labelledBy={`share-post-${String(i)}`}>
          <Byline
            avatar={<Avatar name={p.name} src={p.avatar} size="post" decorative />}
            name={p.name}
            nameId={`share-post-${String(i)}`}
            handle={p.handle}
            end={<Stamp glyph={{ icon: "public", label: "Public" }} date={new Date(Date.now() - i * 3_600_000)} />}
          />
          <p className="m-0 whitespace-pre-line">{p.text}</p>
        </Entry>
      ))}
    </div>
  );
}

function AtHome({ state, onAgain }: { state: ShareState; onAgain: () => void }) {
  const notice =
    state === "looking-up" ? (
      <FeedNotice start>{words.lookingUp}</FeedNotice>
    ) : state === "not-found" ? (
      <FeedNotice start alert>
        {words.notFound}
      </FeedNotice>
    ) : state === "posted" ? (
      <FeedNotice start action={<TextButton onPress={noop}>{words.close}</TextButton>}>
        {words.posted}
      </FeedNotice>
    ) : state === "close-refused" ? (
      <FeedNotice start>{words.closeRefused}</FeedNotice>
    ) : state === "account-not-found" ? (
      <FeedNotice start alert action={<TextButton onPress={noop}>{words.search}</TextButton>}>
        {words.accountNotFound}
      </FeedNotice>
    ) : state === "left" ? (
      <FeedNotice start action={<TextButton onPress={onAgain}>{words.again}</TextButton>}>
        {words.left}
      </FeedNotice>
    ) : undefined;
  return (
    <AppFrame home>
      <ScreenStack>
        {notice}
        <Timeline own={state === "posted" || state === "close-refused"} />
      </ScreenStack>
    </AppFrame>
  );
}

// --- The page, in the variant picked, and the app's composer over it ----------------------------------------------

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
  const open = state === "composing" || state === "not-found";
  const target: ComposeTarget = { kind: "new" };
  const again = () => {
    setState("composing");
  };
  return (
    <AppDataProvider data={data}>
      <MenuSheet sheet={narrow}>
        <Options
          id="share-page"
          variants={{
            screen: <OwnScreen state={state} onAgain={again} />,
            popup: <Popup state={state} onAgain={again} />,
            home: <AtHome state={state} onAgain={again} />,
          }}
        />
        <ComposeLayer
          target={open ? target : undefined}
          initial={{ ...emptyComposeDraft(target, defaultComposeSettings, "share"), text: shared }}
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
/** The post to reply to was not found: the composer opens without it. */
export const NotFound: Story = { parameters: { share: "not-found" } };
/** Posted: the page offers to close the window, or home. */
export const Posted: Story = { parameters: { share: "posted" } };
/** Posted, in a tab the browser did not let the page close. */
export const CloseRefused: Story = { parameters: { share: "close-refused" } };
/** The composer left without posting: back to it, or close. */
export const Left: Story = { parameters: { share: "left" } };
/** /intent?follow= (#3917): the account to follow was not found; search, or home. */
export const AccountNotFound: Story = { parameters: { share: "account-not-found" } };
