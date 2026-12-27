// SPDX-License-Identifier: AGPL-3.0-only

// The app as the screens' stories show it (ADR-0165 §1): the router and the shell of the app, its features, signed in
// to the fake server of @my/e2e, which answers from the scenario as its reader (yuki) reads it, at a screen, in one of
// the states every screen is shown in: normal, empty (every list answers no item), loading (the screen's requests never
// answer), error (they fail) and long (every name and text runs long); and a thread folded (more ancestors and replies
// than its page shows at once). A story names its screen and state in `parameters.fake`, no argument of the reader's;
// right-to-left and the minimum width are the toolbar's locale and viewport, which no story pins. The router keeps
// its own history, so a link inside the app moves the app alone. The host's Stream panel stands in for the stream
// (`parameters.stream` names what it offers): its buttons hand new posts or a notification to the app as the stream
// does, or report a reconnection, through Storybook's channel; the canvas shows the app alone.

import {
  createAppData,
  receiveHomeGap,
  receiveHomeStatuses,
  receiveNotification,
  AppDataProvider,
  watchServer,
  type AppData,
} from "@my/app-data";
import { enterCall, leaveCall, type Call } from "@my/app-features";
import { NavigationProvider } from "@my/design-system";
import {
  createFakeApi,
  fakeHost,
  fakeOrigin,
  type FakeApi,
  type FakeAppTrust,
  type FakeLoginProviderKind,
  type FakeOptions,
} from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { StoryContext } from "@storybook/react-vite";
import { useEffect, useState, type ReactNode } from "react";
import { addons } from "storybook/preview-api";
import { AppRoot } from "./app";
import { Reader } from "./reader";
import { joinStoryCall, type StoryCall } from "./call.samples";
import { createAppRouter } from "./router";

type ScreenState = "normal" | "empty" | "loading" | "error" | "long" | "folded";

/** Where a screen's story opens the app, and the state the fake server answers in. */
export type Fake = {
  /**
   * The app's path (`{provider:github}` in it is the ID of the fake's login provider of that kind, `{app:own:0}` and
   * `{app:authorized:1}` the ID of the fake's app at that index of the apps the reader registered or authorized,
   * `{trust:working}` the ID of the trust policy of that key of the first app of their own,
   * `{invite:0}` the ID of the reader's invite at that index of their list, `{room:1}` the ID of the fake's open room at
   * that index, `{room:opened}` of the room the story's reader opens, `{event:book-swap}` of the fake's event of that
   * key), `{tip:open}` and `{tip:paid}` of the reader's tip of the fake's supporters left open or paid, `{report:deals}`
   * of the fake's report of that key in the moderators' queue, `{admin:rule:0}`, `{admin:relay:0}` and
   * `{admin:provider:0}` of the administration's rule, relay and login provider at that index of the fake's,
   * `{cost:vps}` of the administrators' cost item of that key, `{plan:supporter}` and `{subscription:sam}` of their
   * plan and subscription of that key, `{account:kai}` of the account of the scenario's person of that username,
   * `{moderated:appeal:kai}` of the fake's item of that key of the moderation of accounts (an action,
   * an appeal, a registration, a decision of a hook and its appeal, a sign-up block, an invite: accounts.ts),
   * `{ops:job:dead-email}` and `{ops:error:panic}` of the operations' job and error group of that key, and `{ops:link:held}` the
   * URL, as a query holds it, of their link card of that key (operations.ts),
   * `{server:webhook:alerts}` of the fake's thing of that
   * area and key in the administration (`emoji`, `request`, `announcement`, `webhook`), `{domain:action:spam}` and `{domain:list:shared}` of the fake's
   * domain action and block-list subscription of that key,
   * `announcement:<key>` of an announcement, `list:<index>` of the reader's list at that index and
   * `members:<index>` of its members, `filter:<index>` of the editor of the reader's keyword filter at that index,
   * `action:<index>` of the moderators' action on the reader's account at that index (newest first),
   * `conversation:<index>` of the reader's conversation of direct messages at that index (newest first),
   * `reactions:<key>:<emoji>` of who reacted to a scenario post with an emoji, or the key of a scenario post whose page
   * it opens.
   */
  at: string;
  state?: ScreenState;
  /** Fails the home timeline's first page during the first second; its retry succeeds. */
  failFirst?: boolean;
  /** Opens the app without a session, as a visitor. */
  signedOut?: boolean;
  /** The scenario's person who reads; yuki by default (hana is the administrator, marco a moderator). */
  viewer?: string;
  /** What the server is and says across the screens: its timelines, its closure, its maintenance, being down… */
  server?: Omit<FakeOptions, "viewer" | "visitor" | "failFirst" | "lateMs">;
  /** The reader is in a call, which the shell's bar shows. */
  call?: boolean;
  /** The reader joined a room of the fake, as a press of Join does, and the call went through its steps. */
  joined?: StoryCall;
  /** A newer build of the app waits (the service worker's), which a toast offers. */
  updateReady?: boolean;
  /**
   * Show more pressed once under each list the screen reads by pages: the list holds its second page, where the fake
   * has one.
   */
  more?: boolean;
  /**
   * Next pressed once under the screen's list that pages by Previous and Next, once its first page is in: the list at
   * its second page, the address with it.
   */
  next?: boolean;
};

/** What the Stream panel offers a story: new posts and reconnections of the home timeline, or notifications. */
type Stream = "home" | "notifications";

/**
 * The event the host's Stream panel sends (web/storybook/.storybook/manager.tsx names it too): new posts, a
 * reconnection, or a notification, as the stream would bring them.
 */
const streamEvent = "my/stream:event";
type StreamEvent = { kind: "posts"; count: number } | { kind: "reconnect" } | { kind: "notification" };

/**
 * What the shell asks for on every screen, which every state answers as normal: the reader, the instance and its
 * health, the reader's preferences and rights, and what is around them.
 */
const shell =
  /^\/api\/v1\/(?:accounts\/verify_credentials|instance|instance\/health|preferences|announcements|voice\/rooms|events|admin\/counts|notifications\/marker)$/;

const longName = "with a display name long enough to run past any column it is given, in every locale";
const longText =
  "A paragraph long enough to wrap many times on a phone: it keeps going past the width of any column, with " +
  "a_word_that_has_no_place_to_break_in_it_at_all_until_its_very_end and a link https://example.org/a/very/long/path/that/never/ends";

/** A response's body with every list emptied: the items of a page, the ancestors and descendants of a thread. */
function emptied(body: unknown): unknown {
  if (Array.isArray(body)) return body.map(emptied);
  if (body === null || typeof body !== "object") return body;
  return Object.fromEntries(
    Object.entries(body).map(([key, value]) => [
      key,
      ["items", "ancestors", "descendants"].includes(key) && Array.isArray(value) ? [] : value,
    ]),
  );
}

/** A response's body with every display name and every text run long. */
function lengthened(body: unknown): unknown {
  if (Array.isArray(body)) return body.map(lengthened);
  if (body === null || typeof body !== "object") return body;
  return Object.fromEntries(
    Object.entries(body).map(([key, value]) => {
      if (key === "display_name" && typeof value === "string") return [key, `${value} ${longName}`];
      if (key === "content" && typeof value === "string" && value !== "") return [key, `${value}<p>${longText}</p>`];
      return [key, lengthened(value)];
    }),
  );
}

/** `items` repeated, each copy with an id of its own, until there are `least` of them. */
function grown(items: unknown[], least: number): unknown[] {
  const out = [...items];
  for (let n = 1; items.length > 0 && out.length < least; n++)
    for (const item of items)
      if (out.length < least && item !== null && typeof item === "object")
        out.push({ ...item, id: `${String((item as { id?: unknown }).id)}-${String(n)}` });
  return out;
}

/** A thread's context with more ancestors and replies than its page shows at once, so that both its folds show. */
function folded(body: unknown): unknown {
  if (body === null || typeof body !== "object" || Array.isArray(body)) return body;
  const context = body as { ancestors?: unknown; descendants?: unknown };
  if (!Array.isArray(context.ancestors) || !Array.isArray(context.descendants)) return body;
  return { ...body, ancestors: grown(context.ancestors, 5), descendants: grown(context.descendants, 25) };
}

/**
 * Whether `url` is one of the shell's reads, which every state answers as normal: the open voice rooms and the events
 * only as the column beside the main one reads their first few (`limit`), so that their screens are in the story's
 * state.
 */
const shellRequest = (url: URL) =>
  shell.test(url.pathname) &&
  (!["/api/v1/voice/rooms", "/api/v1/events"].includes(url.pathname) || url.searchParams.has("limit"));

/** The fake server's answers as a screen in `state` gets them. */
function staged(serve: FakeApi["serve"], state: ScreenState): FakeApi["serve"] {
  if (state === "normal") return serve;
  return async (request) => {
    if (request.method !== "GET" || shellRequest(new URL(request.url))) return serve(request);
    if (state === "loading") return new Promise<Response>(() => undefined);
    if (state === "error")
      return Response.json(
        { type: "about:blank", title: "Internal Server Error", status: 500 },
        { status: 500, headers: { "Content-Type": "application/problem+json" } },
      );
    const response = await serve(request);
    if (!response.ok) return response;
    const body: unknown = await response.json();
    const answer = state === "empty" ? emptied(body) : state === "folded" ? folded(body) : lengthened(body);
    return Response.json(answer, {
      status: response.status,
      headers: response.headers,
    });
  };
}

/**
 * The app's path of `at`: a path as it is, with the ID of the fake's login provider of a kind in place of each
 * `{provider:<kind>}` (what a provider's return leaves in the fragment) and the ID of the fake's app at an index of the
 * apps the reader authorized or registered in place of each `{app:authorized:<index>}` and `{app:own:<index>}`, and
 * the ID of the reader's invite at an index of their list in place of each `{invite:<index>}`, the page of the
 * announcement of `announcement:<key>`, the list of who
 * reacted to a scenario post with an emoji of `reactions:<key>:<emoji>` (a reaction's name), the article editor of the
 * reader's draft of `article-draft:<key>` or of their article of `article-edit:<key>`, the editor of the reader's keyword
 * filter of `filter:<index>`, the held-back notifications of the
 * person of `held:<username>`, the page of the reader's newest notification of `notification:<type>`, else the page of
 * the scenario post of that key.
 */
function pathOf(fake: FakeApi, at: string): string {
  if (at.startsWith("/"))
    return at
      .replace(/\{provider:(github|oidc|mastodon)\}/g, (_, kind: FakeLoginProviderKind) => fake.loginProviderId(kind))
      .replace(/\{app:(authorized|own):(\d+)\}/g, (_, list: "authorized" | "own", index: string) =>
        fake.appId(list, Number(index)),
      )
      .replace(/\{trust:(working|failing|unused|mistaken)\}/g, (_, key: FakeAppTrust) => fake.appTrustId(key))
      .replace(/\{invite:(\d+)\}/g, (_, index: string) => fake.inviteId(Number(index)))
      .replace(/\{room:(\d+|ended|hidden|opened)\}/g, (_, room: string) =>
        room === "ended"
          ? fake.voice.endedRoomId()
          : room === "hidden"
            ? fake.voice.hiddenRoomId()
            : room === "opened"
              ? fake.voice.nextRoomId()
              : fake.voice.roomId(Number(room)),
      )
      .replace(/\{event:([\w-]+)\}/g, (_, key: string) => fake.events.id(key))
      .replace(/\{tip:(open|paid)\}/g, (_, key: "open" | "paid") => fake.supporters.tipId(key))
      .replace(/\{report:([\w-]+)\}/g, (_, key: string) => fake.reports.id(key))
      .replace(/\{server:(\w+):([\w-]+)\}/g, (_, area: string, key: string) => fake.staffServer.id(area, key))
      .replace(/\{cost:([\w-]+)\}/g, (_, key: string) => fake.financeAdmin.costId(key))
      .replace(/\{plan:([\w-]+)\}/g, (_, key: string) => fake.supportersAdmin.planId(key))
      .replace(/\{subscription:([\w-]+)\}/g, (_, key: string) => fake.supportersAdmin.subscriptionId(key))
      .replace(/\{admin:(rule|relay|provider):(\d+)\}/g, (_, list: "rule" | "relay" | "provider", index: string) =>
        list === "rule"
          ? fake.admin.ruleId(Number(index))
          : list === "relay"
            ? fake.admin.relayId(Number(index))
            : fake.admin.providerId(Number(index)),
      )
      .replace(/\{account:([\w@.-]+)\}/g, (_, username: string) => fake.accountId(username))
      .replace(/\{moderated:([\w:-]+)\}/g, (_, key: string) => fake.moderation.id(key))
      .replace(/\{ops:((?:job|error|link):[\w-]+)\}/g, (_, key: string) => fake.operations.id(key))
      .replace(/\{domain:(action|list):([\w-]+)\}/g, (_, kind: "action" | "list", key: string) =>
        fake.domains.id(kind, key),
      );
  if (at.startsWith("article-draft:")) return `/articles/new?draft=${fake.idOf(at.slice("article-draft:".length))}`;
  if (at.startsWith("article-edit:")) return `/articles/${fake.idOf(at.slice("article-edit:".length))}/edit`;
  if (at.startsWith("announcement:")) return fake.announcementPath(at.slice("announcement:".length));
  if (at.startsWith("list:")) return fake.listPath(Number(at.slice("list:".length)));
  if (at.startsWith("filter:")) return fake.filterPath(Number(at.slice("filter:".length)));
  if (at.startsWith("action:")) return fake.actionPath(Number(at.slice("action:".length)));
  if (at.startsWith("members:")) return `${fake.listPath(Number(at.slice("members:".length)))}/members`;
  if (at.startsWith("conversation:")) return fake.conversationPath(Number(at.slice("conversation:".length)));
  if (at.startsWith("held:")) return fake.heldPath(at.slice("held:".length));
  if (at.startsWith("notification:")) return fake.notificationPath(at.slice("notification:".length));
  if (at.startsWith("reactions:")) {
    const [, key = "", emoji = ""] = at.split(":");
    return `${fake.postPath(key)}/reactions/${encodeURIComponent(emoji)}`;
  }
  return fake.postPath(at);
}

/** Posts `count` new samples on the fake server and hands them to the timeline as the stream does, as the API's. */
async function post(data: AppData, fake: FakeApi, count: number) {
  fake.newPosts(count);
  const { data: answer } = await data.api.GET("/timelines/home", { params: { query: {} } });
  receiveHomeStatuses(data, answer?.items.slice(0, count) ?? []);
}

/** Hands the app what the Stream panel sends, as the stream would, while `stream` names what the story offers. */
function useStream(data: AppData, fake: FakeApi, stream: Stream | undefined) {
  useEffect(() => {
    if (stream === undefined) return;
    const channel = addons.getChannel();
    const on = (event: StreamEvent) => {
      if (event.kind === "posts" && stream === "home") void post(data, fake, event.count);
      if (event.kind === "reconnect" && stream === "home") receiveHomeGap(data);
      if (event.kind === "notification" && stream === "notifications")
        receiveNotification(data, fake.newNotification());
    };
    channel.on(streamEvent, on);
    return () => {
      channel.off(streamEvent, on);
    };
  }, [data, fake, stream]);
}

/** The app at a screen in a state, on a fake server of its own, fed by the Stream panel. */
/** The call a story's reader is in. */
const sampleCall: Call = {
  roomId: "morning-coffee",
  room: "Morning coffee chat",
  host: "Sam Rivera",
  participants: 12,
  muted: false,
};

/** Puts the reader in the sample call while the story shows, when `call` says so. */
function useSampleCall(call: boolean) {
  useEffect(() => {
    if (!call) return;
    enterCall(sampleCall);
    return () => {
      leaveCall();
    };
  }, [call]);
}

/** Where the app starts again once its session ended. */
const startPath = "/";

/**
 * The app of a story. When it leaves for its start, which it does once its session ended (signing out, revoking the
 * server's own web client), it starts anew there with no session, on a server of its own, as a page that loads anew
 * does: the data of the ended session reads nothing more.
 */
export function StoryApp(props: Fake & { stream: Stream | undefined }) {
  const [restarted, setRestarted] = useState(false);
  return restarted ? (
    <StoryPage key="restarted" {...props} at={startPath} signedOut onRestart={setRestarted} />
  ) : (
    <StoryPage {...props} onRestart={setRestarted} />
  );
}

/**
 * Reads the second page of each list of `data` read by pages, once its first is in, as Show more pressed once does:
 * the next page asked of the query as its observer asks it.
 */
function readSecondPages(data: AppData) {
  const asked = new Set<string>();
  data.queryClient.getQueryCache().subscribe(({ query }) => {
    const pages: unknown = query.state.data;
    if (query.state.status !== "success" || asked.has(query.queryHash)) return;
    if (pages === null || typeof pages !== "object" || !("pages" in pages) || !Array.isArray(pages.pages)) return;
    if (pages.pages.length !== 1 || !("getNextPageParam" in query.options)) return;
    asked.add(query.queryHash);
    // A list with no next page keeps the page it holds, asking nothing.
    void query.fetch(undefined, { meta: { fetchMore: { direction: "forward" } } }).catch(() => undefined);
  });
}

/**
 * Presses Next under the screen's paged list once it shows, when `next`: the last pager of the page
 * (`[data-pager]`, the design system's), which is the list's where a window of periods stands over it.
 */
function usePressedNext(next: boolean) {
  useEffect(() => {
    if (!next) return undefined;
    const timer = setInterval(() => {
      const button = [...document.querySelectorAll<HTMLButtonElement>("nav[data-pager] div > button:nth-child(2)")].at(
        -1,
      );
      if (button === undefined || button.disabled) return;
      clearInterval(timer);
      button.click();
    }, 50);
    return () => {
      clearInterval(timer);
    };
  }, [next]);
}

function StoryPage({
  at,
  state = "normal",
  failFirst = false,
  signedOut = false,
  viewer,
  server,
  call = false,
  joined,
  updateReady = false,
  more = false,
  next = false,
  stream,
  onRestart,
}: Fake & { stream: Stream | undefined; onRestart: (restarted: true) => void }) {
  const [{ fake, data, router, watch }] = useState(() => {
    const fake = createFakeApi({
      failFirst,
      visitor: signedOut,
      ...(viewer === undefined ? {} : { viewer }),
      ...server,
    });
    const watch = watchServer({ server: fakeOrigin, fetch: staged(fake.serve, state), followDevice: false });
    if (updateReady) watch.offerUpdate();
    const data = createAppData(
      createClient({
        server: fakeOrigin,
        retry: { disabled: true },
        fetch: watch.fetch,
        // The story's locale, as the app's session sends the reader's: the fake words what the server words in it.
        acceptLanguage: () => document.documentElement.lang,
      }),
      undefined,
      watch,
    );
    const router = createAppRouter({
      data: signedOut ? null : data,
      config: { apiOrigin: fakeOrigin, instanceName: fakeHost, defaultLocale: "en", clientId: "my-web" },
      at: pathOf(fake, at),
      // A story's app has no page to load anew: leaving for the start, it starts anew there (`StoryApp`), and what
      // leaves it for anywhere else (a login provider's page) goes there within it.
      leave: (href) => {
        if (href === startPath) onRestart(true);
        else void router.navigate({ href });
      },
    });
    if (more) readSecondPages(data);
    return { fake, data, router, watch };
  });
  useEffect(
    () => () => {
      watch.stop();
    },
    [watch],
  );
  usePressedNext(next);
  useSampleCall(call);
  useEffect(() => (joined === undefined ? undefined : joinStoryCall(data, fake, joined)), [data, fake, joined]);
  useStream(data, fake, stream);
  return <AppRoot router={router} visitor={data} />;
}

/**
 * A part of the app for a visitor, without the router, on the fake server as `server` says: the server's data a
 * visitor reads, the reader's language, and links that go nowhere. For a page the shell shows in place of its screens
 * (the landing page), where a story compares arrangements of it that the router does not choose between.
 */
export function VisitorPart({ server, children }: { server?: Fake["server"]; children: ReactNode }) {
  const [data] = useState(() => {
    const fake = createFakeApi({ visitor: true, ...server });
    return createAppData(
      createClient({
        server: fakeOrigin,
        retry: { disabled: true },
        fetch: fake.serve,
        acceptLanguage: () => document.documentElement.lang,
      }),
    );
  });
  return (
    <AppDataProvider data={data}>
      <Reader signedIn={false}>
        <NavigationProvider navigate={() => undefined}>{children}</NavigationProvider>
      </Reader>
    </AppDataProvider>
  );
}

/** The parameters of a screen's story: the fake server's screen and state, what the Stream panel offers. */
type ScreenParameters = { fake?: Fake; stream?: Stream };

const fakeOf = (parameters: ScreenParameters): Fake => parameters.fake ?? { at: "/" };

/** The fake server's screen and state of a story, for its meta or the story itself: `screen({ at: "/" })`. */
export const screen = (fake: Fake, stream?: Stream) => ({ fake, ...(stream ? { stream } : {}) });

/**
 * What every screen's story shares: the whole app, edge to edge, which places its own shortcuts, and a new app for
 * each story. Tagged `themes`, the check of every story shows it in dark too.
 */
export const screenMeta = {
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  render: (_: unknown, { id, parameters }: StoryContext) => {
    const p = parameters as ScreenParameters;
    return <StoryApp key={id} {...fakeOf(p)} stream={p.stream} />;
  },
};
