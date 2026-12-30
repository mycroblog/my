// SPDX-License-Identifier: AGPL-3.0-only

// The app's frame in every state of the shell (ADR-0110 §11, ADR-0125 §4, ADR-0088, ADR-0028 §11–§12), a story per
// state, whole and edge to edge, so that each reads at the phone, tablet and PC widths of the toolbar's viewport: a
// reader at home with every section around them; a moderator, whose places end with moderation (its count), admin and
// finance; a server with its local and federated timelines off; a single-user server; a visitor not signed in; the
// closure announced; the reader offline and the server down; a call, connecting, connecting again, muted by its host,
// and its sound held back until a press; the toasts of a newer version; the column beside the main one with none of its sections but the notifications, which have none yet; the reader in their direct
// messages, whose place counts the unread conversations; the menu's sheet open; and the stream of the session
// connecting, connecting again and stopped (open in every other story of a reader). Its words are samples in English.

import { breakpoint, color } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState, useSyncExternalStore, type ReactNode } from "react";
import { Avatar } from "./avatar";
import { Button } from "./button";
import { Byline, Entry, Stamp } from "./entry";
import { FormActions, FormHead, FormLink, FormLinks, FormPage, FormPageFooter, FormText } from "./form-page";
import { MenuGroup, MenuItem } from "./menu";
import { HeadcountMark } from "./voice";
import { images } from "./samples";
import {
  CallBar,
  Frame,
  FrameAction,
  FrameAside,
  FrameBanner,
  FrameBanners,
  FrameDock,
  FrameFold,
  FrameFooter,
  FrameHeading,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  FrameStream,
  Meter,
  NavItem,
  NavList,
  NavMenu,
  FrameActions,
  SectionLine,
  SectionList,
  SectionNote,
  Toast,
  type StreamState,
} from "./shell";
import type { IconName } from "./icons";
import { dateFormat } from "./zone";

// A stand-in for the brand's wordmark, a short word about twice as wide as it is tall, in the text's color of a scheme.
const wordmark = (fill: string) =>
  `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 44 24" width="44" height="24"><text x="2" y="19" font-family="system-ui, sans-serif" font-size="21" font-style="italic" font-weight="800" fill="${fill}">my</text></svg>`)}`;

// A server's own wordmark in the text's color of a scheme, drawn in paths: a ring and two strokes over a bar, 1160 by
// 668 as a server's was (ratio 1.74), or four times as wide as it is tall (`long`), wider than the rail.
const ownWordmark = (fill: string, long = false) => {
  const [w, h, width] = long ? [400, 100, 2672] : [174, 100, 1160];
  const strokes = long
    ? `<path d="M110 24 V76 M110 24 L140 76 V24 M170 24 V76 H200 M230 24 V76 M230 24 H262 M230 50 H256 M290 24 L320 76 M320 24 L290 76 M350 24 V76 H382"/>`
    : `<path d="M98 24 L116 76 M124 24 L142 76 M150 24 V76"/>`;
  return `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${width}" height="668"><g fill="none" stroke="${fill}" stroke-width="12" stroke-linecap="round" stroke-linejoin="round"><circle cx="50" cy="50" r="28"/>${strokes}</g><circle cx="50" cy="50" r="8" fill="${fill}"/><rect x="88" y="86" width="${w - 96}" height="6" rx="3" fill="${fill}" opacity=".45"/></svg>`)}`;
};

type Who = "reader" | "staff" | "visitor";
type At = "/" | "/local" | "/public" | "/notifications" | "/direct" | "/search" | "/@yuki" | "/settings";

/** A state of the shell: who reads, what the server offers, and what crosses the screens now. */
type ShellState = {
  who?: Who;
  at?: At;
  /** The timelines the server offers besides home. */
  timelines?: ("local" | "federated")[];
  singleUser?: boolean;
  /**
   * The server's own logo in place of the wordmark: a square one, or a wordmark with its version for dark, as wide as a
   * server's was (`wide`) or wider than the rail (`long`).
   */
  logo?: boolean | "wide" | "long";
  closure?: boolean;
  connection?: "offline" | "outage";
  call?: boolean;
  /** The reader's microphone muted in the call. */
  muted?: boolean;
  /**
   * What the call goes through: connecting, connecting again, the host muted the reader, or the browser holds its
   * sound back until a press.
   */
  callState?: "connecting" | "reconnecting" | "mutedByHost" | "soundHeld" | "handsRaised";
  /** The reader listens in the call and does not speak: the bar has no microphone. */
  listener?: boolean;
  toast?: "stale" | "required";
  /** The sections of the column beside the main one: all, some (rooms and the meter left out), or none. */
  around?: "all" | "some" | "none";
  /** The server lets the reader write articles (`article_authoring`); else no entry to the article editor shows. */
  articles?: boolean;
  /** The Menu open, where it shows. */
  menu?: boolean;
  /** The state of the reader's stream (open unless given); a visitor has none. */
  stream?: StreamState;
};

// Placeholders of the copy role's words for each state of the stream.
const streamLabel: Record<StreamState, string> = {
  connecting: "Connecting…",
  open: "Connected",
  reconnecting: "Reconnecting…",
  stopped: "Disconnected",
};

// Under `tablet` the tab bar shows, and its Menu; from it, the rail or the sidebar and theirs.
const phone = `(width < ${String(breakpoint.tablet)}rem)`;
const subscribePhone = (listener: () => void) => {
  const list = window.matchMedia(phone);
  list.addEventListener("change", listener);
  return () => {
    list.removeEventListener("change", listener);
  };
};

type Place = {
  href:
    | At
    | "/bookmarks"
    | "/moderation"
    | "/admin"
    | "/finance"
    | "/announcements"
    | "/voice"
    | "/events"
    | "/about/costs"
    | "/articles/new"
    | "/login";
  icon: IconName;
  label: string;
};

const unreadNotifications = 3;
const unreadConversations = 2;
const reportsToHandle = 12;

const directMessages: Place = {
  href: "/direct",
  icon: "directMessages",
  label: "Direct messages",
};

/**
 * The places: the tab bar's, the rest the menu's sheet holds (the direct messages first), the rights' and the rail's
 * and the sidebar's, one list in one order with the direct messages after the notifications.
 */
function places(state: ShellState) {
  const { tabs, rest, rights } = placesOf(state);
  if (state.who === "visitor") return { tabs, rest, rights, side: [...tabs, ...rest] };
  const side = [...tabs, ...rest].flatMap((p) => (p.href === "/notifications" ? [p, directMessages] : [p]));
  return { tabs, rest: [directMessages, ...rest], rights, side };
}

function placesOf({ who = "reader", timelines = ["local", "federated"], singleUser = false }: ShellState) {
  const offered = singleUser ? [] : timelines;
  const timeline: Place[] = [
    ...(offered.includes("local") ? [{ href: "/local", icon: "local", label: "Local" } as const] : []),
    ...(offered.includes("federated") ? [{ href: "/public", icon: "federated", label: "Federated" } as const] : []),
  ];
  if (who === "visitor")
    return {
      tabs: [...timeline, { href: "/search", icon: "search", label: "Search" }] as Place[],
      rest: [] as Place[],
      rights: [] as Place[],
    };
  return {
    tabs: [
      { href: "/", icon: "home", label: "Home" },
      ...timeline,
      { href: "/notifications", icon: "notifications", label: "Notifications" },
      { href: "/search", icon: "search", label: "Search" },
    ] as Place[],
    rest: [
      { href: "/@yuki", icon: "profile", label: "Profile" },
      { href: "/bookmarks", icon: "bookmark", label: "Bookmarks" },
      { href: "/settings", icon: "settings", label: "Settings" },
    ] as Place[],
    rights:
      who === "staff"
        ? ([
            { href: "/moderation", icon: "moderation", label: "Moderation" },
            { href: "/admin", icon: "admin", label: "Admin" },
            { href: "/finance", icon: "finance", label: "Finance" },
          ] as Place[])
        : [],
  };
}

function Item({ place, at }: { place: Place; at: At }) {
  const count =
    place.href === "/notifications"
      ? unreadNotifications
      : place.href === "/direct"
        ? unreadConversations
        : place.href === "/moderation"
          ? reportsToHandle
          : undefined;
  return (
    <NavItem
      href={place.href}
      icon={place.icon}
      label={place.label}
      current={place.href === at}
      count={count}
      countLabel={
        count === undefined ? undefined : `${String(count)} ${place.href === "/moderation" ? "waiting" : "unread"}`
      }
    />
  );
}

const footer = (
  <FrameFooter
    label="This server"
    shortcuts="Keyboard shortcuts"
    links={[
      { href: "/about", label: "About", icon: "about" },
      { href: "/terms", label: "Terms", icon: "file" },
      { href: "/privacy", label: "Privacy", icon: "file" },
    ]}
  />
);

const announcements = [
  {
    id: "a1",
    title: "Scheduled maintenance on Sunday, 03:00–04:00 UTC",
    unread: true,
    when: "2h ago",
  },
  {
    id: "a2",
    title: "Custom emoji requests are open",
    unread: true,
    when: "1d ago",
  },
  {
    id: "a3",
    title: "Welcome to the server: read the rules before you post",
    unread: false,
    when: "12d ago",
  },
];

/** The unread announcements alone; the menu leads to all of them. */
function Announcements() {
  return (
    <FrameSection
      id="around-announcements"
      icon="announcements"
      href="/announcements"
      heading="Announcements"
      all={{ text: "All", name: "All announcements" }}
    >
      <SectionList>
        {announcements
          .filter((a) => a.unread)
          .map((a) => (
            <SectionLine key={a.id} href={`/announcements/${a.id}`} title={a.title} caption={a.when} unread="Unread" />
          ))}
      </SectionList>
    </FrameSection>
  );
}

/** The latest notifications, the unread marked; with none, the section says so. */
function Notifications({ none = false }: { none?: boolean }) {
  return (
    <FrameSection
      id="around-notifications"
      icon="notifications"
      href="/notifications"
      heading="Notifications"
      all={{ text: "All", name: "All notifications" }}
    >
      {none ? (
        <SectionNote state="empty" icon="notifications" text="No notifications yet." />
      ) : (
        <SectionList>
          <SectionLine
            href="/@mika/status/1"
            icon="favourite"
            title={
              <>
                <strong>Mika</strong> favorited your post
              </>
            }
            caption="5m ago"
            unread="Unread"
          />
          <SectionLine
            href="/@ren"
            icon="follow"
            title={
              <>
                <strong>Ren</strong> followed you
              </>
            }
            caption="1h ago"
            unread="Unread"
          />
          <SectionLine
            href="/@sora/status/2"
            icon="boost"
            title={
              <>
                <strong>Sora with a display name long enough to wrap</strong> boosted your post
              </>
            }
            caption="3h ago"
          />
          <SectionLine
            href="/events/1"
            icon="events"
            title="Fediverse meetup in Tokyo starts in 1 day"
            caption="1d ago"
          />
        </SectionList>
      )}
    </FrameSection>
  );
}

function Around({ who = "reader", at = "/", around = "all" }: ShellState) {
  const reader = who !== "visitor";
  const all = around === "all";
  return (
    <FrameAside label="Server activity">
      {around !== "none" && reader && <Announcements />}
      {all && reader && (
        <FrameSection
          id="around-rooms"
          icon="room"
          href="/voice"
          heading="Voice chat rooms"
          all={{ text: "All", name: "All voice chat rooms" }}
        >
          <SectionList>
            <SectionLine
              href="/voice/1"
              glyph="☕"
              title="Morning coffee chat"
              caption={
                <>
                  Hosted by Mika <HeadcountMark count={{ shown: "12", label: "12 in the room" }} />
                </>
              }
            />
            <SectionLine
              href="/voice/2"
              glyph="🎉"
              title="Release party for v0.2"
              caption={
                <>
                  Hosted by Ren <HeadcountMark count={{ shown: "48", label: "48 in the room" }} />
                </>
              }
            />
            <SectionLine
              href="/voice/3"
              title="A room with a name long enough to wrap onto a second line in this column"
              caption={
                <>
                  Hosted by Sora <HeadcountMark count={{ shown: "3", label: "3 in the room" }} />
                </>
              }
            />
          </SectionList>
        </FrameSection>
      )}
      {around !== "none" && (
        <FrameSection id="around-events" icon="events" href="/events" heading="Upcoming events">
          <SectionList>
            <SectionLine href="/events/1" title="Fediverse meetup in Tokyo" caption="Sat, Nov 21, 19:00" />
            <SectionLine href="/events/2" title="Moderators' office hours" caption="Tue, Nov 24, 12:00" />
          </SectionList>
        </FrameSection>
      )}
      {reader && at !== "/notifications" && <Notifications none={around === "none"} />}
      {all && (
        <FrameSection id="around-funding" icon="funding" href="/about/costs" heading="Funding">
          <Meter value={0.72} label="Share of this month's costs covered" caption="of November's costs covered" />
        </FrameSection>
      )}
      {footer}
    </FrameAside>
  );
}

const posts = [
  {
    name: "Mika",
    handle: "@mika@my.example",
    avatar: images.dusk,
    text: "The sunset over the bay tonight was something else. Took the long way home just to keep watching it.",
  },
  {
    name: "Ren",
    handle: "@ren@my.example",
    avatar: images.snow,
    text: "v0.2 is out: quotes, polls and the new composer. Thanks to everyone who tested it.",
  },
  {
    name: "Sora",
    handle: "@sora@my.example",
    avatar: images.logo,
    text: "Reminder that the voice room for the meetup opens at 19:00. Bring questions!",
  },
];

function Feed() {
  return (
    <div className="grid gap-feed">
      {posts.map((p, i) => (
        <Entry key={p.handle} labelledBy={`post-${String(i)}`}>
          <Byline
            avatar={<Avatar name={p.name} src={p.avatar} size="post" decorative />}
            name={p.name}
            nameId={`post-${String(i)}`}
            handle={p.handle}
            end={
              <Stamp glyph={{ icon: "public", label: "Public" }} date={new Date(Date.now() - (i + 1) * 3_600_000)} />
            }
          />
          <p className="m-0">{p.text}</p>
        </Entry>
      ))}
    </div>
  );
}

function Banners({ closure, connection }: ShellState) {
  if (!closure && connection === undefined) return null;
  return (
    <FrameBanners label="Server and connection status">
      {closure && (
        <FrameBanner
          icon="caution"
          strong
          links={[
            { href: "/settings/export", label: "Export your data" },
            { href: "/settings/move", label: "Move your account" },
          ]}
        >
          This server closes on March 31, 2027. Export your data by April 30, 2027.
        </FrameBanner>
      )}
      {connection === "offline" && (
        <FrameBanner
          icon="offline"
          links={[
            {
              href: "https://status.my.example",
              label: "Service status",
              newTab: "(opens in a new tab)",
            },
          ]}
        >
          You are offline. What you see may be out of date until you reconnect.
        </FrameBanner>
      )}
      {connection === "outage" && (
        <FrameBanner
          icon="error"
          strong
          links={[
            {
              href: "https://status.my.example",
              label: "Service status",
              newTab: "(opens in a new tab)",
            },
          ]}
        >
          The server is not answering. What you see may be out of date until it is back.
        </FrameBanner>
      )}
    </FrameBanners>
  );
}

function Shell(state: ShellState) {
  const { who = "reader", at = "/", call, callState, toast, logo, around = "all", stream = "open" } = state;
  const [muted, setMuted] = useState(state.muted ?? callState === "mutedByHost");
  const [held, setHeld] = useState(callState === "soundHeld");
  // The frame holds two Menus, one hidden at any width: the one that shows is the open one.
  const [menu, setMenu] = useState(state.menu ?? false);
  const onPhone = useSyncExternalStore(
    subscribePhone,
    () => window.matchMedia(phone).matches,
    () => false,
  );
  const { tabs, rest, rights, side } = places(state);
  const reader = who !== "visitor";
  const articles = reader && (state.articles ?? true);
  const composes = reader && (at === "/" || at === "/local" || at === "/public" || at === "/@yuki");
  // A reader who may write articles: New article, tonal under New post in the rail and the sidebar; on a phone, the
  // first row of the menu's sheet, and the floating New post's menu (a long press) as a shortcut.
  const articleMenu = articles
    ? {
        label: "New",
        children: (
          <MenuGroup>
            <MenuItem id="post" icon="compose">
              New post
            </MenuItem>
            <MenuItem id="article" icon="article">
              New article
            </MenuItem>
          </MenuGroup>
        ),
      }
    : undefined;
  const primary = reader ? (
    <FrameActions>
      <FrameAction icon="compose" label="New post" onPress={() => undefined} />
      {articles && <FrameAction icon="article" label="New article" secondary onPress={() => undefined} />}
    </FrameActions>
  ) : (
    <FrameAction icon="signIn" label="Sign in" onPress={() => undefined} />
  );
  const write: Place[] = articles ? [{ href: "/articles/new", icon: "article", label: "New article" }] : [];
  const callBar = call ? (
    <CallBar
      href="/voice/1"
      room="Morning coffee chat"
      count={{ shown: "12", label: "12 in the room" }}
      detail={
        callState === "connecting"
          ? "Connecting…"
          : callState === "reconnecting"
            ? "Reconnecting…"
            : callState === "mutedByHost" && muted
              ? "The host muted you"
              : callState === "handsRaised"
                ? "4 hands raised"
                : "Hosted by Mika"
      }
      mark={callState === "handsRaised" ? { icon: "hand", figure: "4" } : undefined}
      busy={callState === "connecting" || callState === "reconnecting"}
      hear={
        held
          ? {
              label: "Tap to hear",
              onPress: () => {
                setHeld(false);
              },
            }
          : undefined
      }
      muted={muted}
      micLabel={muted ? "Unmute" : "Mute"}
      onMic={
        state.listener === true
          ? undefined
          : () => {
              setMuted(!muted);
            }
      }
      leaveLabel="Leave"
      onLeave={() => undefined}
    />
  ) : undefined;
  const list = (items: Place[]) =>
    items.length === 0 ? null : (
      <NavList>
        {items.map((p) => (
          <Item key={p.href} place={p} at={at} />
        ))}
      </NavList>
    );
  // What is around the reader, whose sections the column beside the main one shows from `wide`: the menu leads to
  // their screens at every width (the funding meter's while the server shows it).
  const server: Place[] = reader
    ? [
        {
          href: "/announcements",
          icon: "announcements",
          label: "Announcements",
        },
        { href: "/voice", icon: "room", label: "Voice rooms" },
        { href: "/events", icon: "events", label: "Events" },
        ...(around === "all"
          ? [
              {
                href: "/about/costs",
                icon: "funding",
                label: "Funding",
              } as const,
            ]
          : []),
      ]
    : [
        { href: "/login", icon: "signIn", label: "Sign in" },
        { href: "/events", icon: "events", label: "Events" },
      ];
  const staff = rights.length > 0;
  // The rail and the sidebar hold the reader's and the staff's places themselves; their menu holds the rest.
  const sideMenu = (
    <NavList>
      <NavMenu label="Menu" footer={footer} open={menu && !onPhone} onOpenChange={setMenu}>
        {list(server)}
      </NavMenu>
    </NavList>
  );
  let toasts: ReactNode;
  if (toast === "stale")
    toasts = (
      <Toast action="Update" onAction={() => undefined} closeLabel="Close" onClose={() => undefined}>
        A newer version of the app is ready.
      </Toast>
    );
  if (toast === "required")
    toasts = (
      <Toast action="Update" onAction={() => undefined}>
        This version of the app no longer works with the server. Update it to continue.
      </Toast>
    );
  return (
    <Frame>
      <FrameSide label="Main">
        <FrameMark
          href="/"
          label="my.example"
          light={wordmark(color.text.light)}
          dark={wordmark(color.text.dark)}
          logo={
            logo === "wide" || logo === "long"
              ? ownWordmark(color.text.light, logo === "long")
              : logo
                ? images.logo
                : undefined
          }
          logoDark={logo === "wide" || logo === "long" ? ownWordmark(color.text.dark, logo === "long") : undefined}
        />
        {primary}
        {list(side)}
        {list(rights)}
        {sideMenu}
        {callBar}
      </FrameSide>
      <FrameMain>
        <Banners {...state} />
        <FrameHeading>Home</FrameHeading>
        {reader && at === "/" && (
          <FrameFold icon="announcements" href="/announcements">
            {`${String(announcements.filter((a) => a.unread).length)} unread announcements`}
          </FrameFold>
        )}
        <Feed />
      </FrameMain>
      <Around {...state} />
      {reader && <FrameStream state={stream} label={streamLabel[stream]} />}
      <FrameDock
        label="Main"
        tabs={
          <NavList>
            {tabs.map((p) => (
              <Item key={p.href} place={p} at={at} />
            ))}
            <NavMenu
              label="Menu"
              marked={staff}
              count={reader ? unreadConversations : undefined}
              markLabel={[
                ...(reader ? [`${String(unreadConversations)} unread in direct messages`] : []),
                ...(staff ? [`${String(reportsToHandle)} waiting in moderation`] : []),
              ].join(", ")}
              footer={footer}
              open={menu && onPhone}
              onOpenChange={setMenu}
            >
              {list(write)}
              {list(rest)}
              {list(rights)}
              {list(server)}
            </NavMenu>
          </NavList>
        }
        call={callBar}
        action={
          reader ? (
            composes ? (
              <FrameAction icon="compose" label="New post" onPress={() => undefined} menu={articleMenu} />
            ) : undefined
          ) : (
            <FrameAction icon="signIn" label="Sign in" labelled onPress={() => undefined} />
          )
        }
        toasts={toasts}
      />
    </Frame>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = {
  title: "Shell",
  tags: ["themes"],
  parameters: { layout: "fullscreen" },
  render: (args) => <Shell {...args} />,
} satisfies Meta<ShellState>;
export default meta;

type Story = StoryObj<Meta<ShellState>>;

export const Home: Story = { args: {} };
export const Staff: Story = { args: { who: "staff", at: "/notifications" } };
export const TimelinesOff: Story = { args: { timelines: [], at: "/@yuki" } };
export const SingleUser: Story = { args: { singleUser: true, logo: true } };
export const WideLogo: Story = { args: { logo: "wide" } };
export const LongLogo: Story = { args: { logo: "long" } };
export const SignedOut: Story = {
  args: { who: "visitor", at: "/local", around: "some" },
};
export const ClosureAnnounced: Story = { args: { closure: true } };
export const Offline: Story = {
  args: { closure: true, connection: "offline" },
};
export const Outage: Story = {
  args: { connection: "outage", at: "/notifications" },
};
export const InCall: Story = { args: { call: true } };
export const InCallMuted: Story = {
  args: { call: true, muted: true, who: "staff" },
};
/** A call the reader listens in: Leave alone, no microphone. */
export const InCallListening: Story = { args: { call: true, listener: true } };
export const InCallConnecting: Story = { args: { call: true, callState: "connecting" } };
export const InCallReconnecting: Story = { args: { call: true, callState: "reconnecting" } };
export const InCallMutedByHost: Story = { args: { call: true, callState: "mutedByHost" } };
/** Four hands are up in the room the reader hosts: the words after the hand's glyph, in the detail's place. */
export const InCallHandsRaised: Story = { args: { call: true, callState: "handsRaised" } };
export const InCallSoundHeld: Story = { args: { call: true, callState: "soundHeld" } };
export const UpdateReady: Story = { args: { toast: "stale", call: false } };
export const UpdateRequired: Story = {
  args: { toast: "required", at: "/notifications" },
};
export const AroundEmpty: Story = { args: { around: "none" } };
/** The server keeps articles to a role the reader does not have: no New article anywhere. */
export const ArticlesNotAllowed: Story = { args: { articles: false } };
/** The direct messages' place, where the reader is, with the unread conversations' count. */
export const DirectMessages: Story = { args: { at: "/direct" } };
// The menu open where it shows: the tab bar's sheet on a phone, the popover beside the rail's or the sidebar's
// entry from `tablet`, the one menu either way.
export const MenuOpen: Story = { args: { who: "staff", menu: true } };
// The stream of the session before its first open, after a failure until the next, and refused for good; a closure's
// banner under the dot on a phone.
export const StreamConnecting: Story = { args: { stream: "connecting" } };
export const StreamReconnecting: Story = { args: { stream: "reconnecting", closure: true } };
export const StreamStopped: Story = { args: { stream: "stopped" } };

const server = {
  name: "my.example",
  description: "A small server for people who like the sea, photography and slow mornings.",
};
const pageWordmark = { light: wordmark(color.text.light), dark: wordmark(color.text.dark) };
const statusFooter = (
  <FormPageFooter
    label="This server"
    links={[
      { href: "https://status.my.example", label: "Service status" },
      { href: "/about", label: "About" },
    ]}
  />
);

/** When the maintenance is expected to end: two hours from now, on the hour. */
const backBy = new Date(Math.ceil((Date.now() + 2 * 3_600_000) / 3_600_000) * 3_600_000);

// In place of every screen while the server is down for maintenance (ADR-0088 §10, §11): what it is, when it is
// expected back right under it, strong, in the reader's time zone, named; the operator's words; and the status page,
// once. The server reads no database meanwhile, so the page shows none of it: no name, no logo, no link to its pages.
export const Maintenance: Story = {
  render: () => (
    <FormPage wordmark={pageWordmark}>
      <FormHead title="Under maintenance">
        <FormText>
          <strong>
            Expected to end by{" "}
            {dateFormat("en", undefined, {
              weekday: "long",
              hour: "numeric",
              minute: "2-digit",
              timeZoneName: "long",
            }).format(backBy)}
          </strong>
        </FormText>
        <FormText>
          The server is under maintenance. Your posts and other data are kept, and this page reloads when it ends.
        </FormText>
      </FormHead>
      <FormText>Moving the database to a larger disk. Thanks for your patience! — the admins</FormText>
      <FormLinks>
        <FormLink href="https://status.my.example" newTab="(opens in a new tab)">
          Check the service status
        </FormLink>
      </FormLinks>
    </FormPage>
  ),
};

// After the closing date, in place of every screen of a signed-in reader (ADR-0088 §2): the closure, the export
// until its deadline, and signing out.
export const Closed: Story = {
  render: () => (
    <FormPage server={server} wordmark={pageWordmark} footer={statusFooter}>
      <FormHead title="my.example has closed">
        <FormText>You can download your data until April 30, 2027.</FormText>
      </FormHead>
      <FormText>Thank you for six good years. — the admins</FormText>
      <FormActions>
        <Button kind="primary">Request an export of your data</Button>
        <Button>Download your follows as CSV</Button>
      </FormActions>
      <FormLinks>
        <FormLink href="/logout">Sign out</FormLink>
      </FormLinks>
    </FormPage>
  ),
};
