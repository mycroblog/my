// SPDX-License-Identifier: AGPL-3.0-only
// The browser's session with its server (ADR-0090 §16): the refresh token is the HttpOnly cookie __Host-my_rt, which
// only POST /oauth/token/refresh reads, and the access token it trades for lives in memory alone. The client API
// takes the access token as a Bearer token.
//
// The tabs of the browser share the session: a refresh rotates the cookie and revokes the access token it replaces,
// and two refreshes with one cookie at once revoke the whole session as a reuse. So the tabs form a group of
// @my/platform (ADR-0028 §18): one tab at a time holds its lock to renew the token, first asks the other tabs for one,
// trades the cookie only when none has a usable one, and passes the new token to every tab. The token goes over the
// channel from memory to memory, never to storage. A browser without the group renews the token in each tab.
//
// Signing out ends it (ADR-0090 §13): the web client revokes its access token at the revocation endpoint (RFC 7009),
// and the server ends the token's family and the session of the sign-in pages that authorized it, and deletes the
// cookie. Without a token there is nothing to revoke with: the family has ended (the server refused the cookie), but
// the session of the sign-in pages may still live, and only those pages can end it, so the caller is told which of
// the two happened. Either way this tab's cache of server data is emptied, and every other tab of the browser is told
// that the reader signed out, so that it leaves too (`onSignedOutElsewhere`).
//
// Signing out waits for the server at most `signOutLimitMs`, the renewal of an expired token and the wait for the tabs'
// lock included: past it, what was asked is given up and the sign-out rejects with nothing changed here, as when the
// server fails. The server may have taken a revocation whose answer was lost, so trying again ends signed out either
// way: it answers the revocation of a revoked token as of any other, and refuses the cookie of an ended session.
import { createClient, type TokenSource } from "@mycroblog/mykit";
import { joinTabGroup, type TabGroup } from "@my/platform";
import { closeData, createAppData, type AppData } from "./app-data";
import type { ServerWatch } from "./server";

/** The endpoint that trades the cookie for an access token, and the header it requires. */
const refreshPath = "/oauth/token/refresh";
const refreshHeader = "X-My-Token-Refresh";

/** The endpoint that revokes a token, and with it the session it belongs to. */
const revokePath = "/oauth/revoke";

/** How long before its expiry the access token counts as expired, so that it does not expire on the way. */
const expirySkewMs = 30_000;

/** How long a tab that renews the token waits for another tab to answer with one before it trades the cookie. */
const askTimeoutMs = 100;

/** How long signing out waits for the server, from the token it revokes to the answer of the revocation. */
const signOutLimitMs = 10_000;

type Token = { readonly accessToken: string; readonly expiresAt: number };

/**
 * What the tabs of a session say to each other: a token to use, a question for one, the end of the session (the
 * server refused the cookie), or that the reader signed out in a tab.
 */
type SessionMessage =
  | ({ readonly kind: "token" } & Token)
  | { readonly kind: "ask" }
  | { readonly kind: "ended" }
  | { readonly kind: "signed_out" };

export type SessionTokenSourceOptions = {
  /** The clock, in milliseconds since the Unix epoch; Date.now by default. */
  readonly now?: () => number;
  /** The tabs that share the session; null, the default, renews the token in this tab alone. */
  readonly tabs?: TabGroup | null;
};

/**
 * The access token of the browser's session. It renews the token when it has none or the one it has expires, or when
 * the server refused it, once for every request that asks meanwhile. It answers null when the browser has no session,
 * or its session ended: the server refuses the cookie as an invalid grant.
 */
export class SessionTokenSource implements TokenSource {
  readonly #server: string;
  readonly #fetch: (request: Request) => Promise<Response>;
  readonly #now: () => number;
  readonly #tabs: TabGroup | null;
  #token: Token | null = null;
  #renewal: { readonly token: Promise<string | null>; readonly giveUp: AbortController } | null = null;
  /** Called with each token another tab passes while this tab waits for an answer to its question. */
  #answered: (() => void) | null = null;
  /** Who hears that the reader signed out in another tab. */
  readonly #signedOut = new Set<() => void>();

  constructor(
    server: string,
    fetch: (request: Request) => Promise<Response>,
    { now = Date.now, tabs = null }: SessionTokenSourceOptions = {},
  ) {
    this.#server = server;
    this.#fetch = fetch;
    this.#now = now;
    this.#tabs = tabs;
    tabs?.listen((message) => {
      if (isSessionMessage(message)) this.#receive(message);
    });
  }

  getAccessToken(): Promise<string | null> {
    return this.#usableOrRenew(null);
  }

  refresh(refused: string): Promise<string | null> {
    return this.#usableOrRenew(refused);
  }

  #usableOrRenew(refused: string | null): Promise<string | null> {
    const token = this.#usable(refused);
    return token === null ? this.#renew(refused) : Promise.resolve(token);
  }

  /** The token this tab holds, unless it is about to expire or is the one the server refused. */
  #usable(refused: string | null): string | null {
    const token = this.#token;
    if (token === null || token.accessToken === refused || this.#now() + expirySkewMs >= token.expiresAt) return null;
    return token.accessToken;
  }

  #renew(refused: string | null): Promise<string | null> {
    if (this.#renewal !== null) return this.#renewal.token;
    const giveUp = new AbortController();
    const token = orAborted(giveUp.signal, this.#renewInGroup(refused, giveUp.signal)).finally(() => {
      if (this.#renewal?.giveUp === giveUp) this.#renewal = null;
    });
    this.#renewal = { token, giveUp };
    return token;
  }

  /**
   * Gives up the renewal on its way, if any: it rejects with `reason` for everyone who waits for it, this tab's place
   * at the lock is given back, and the next renewal starts anew. The server answers a cookie whose trade it took and
   * whose answer was lost with the same pair again (ADR-0090 §18).
   */
  giveUpRenewal(reason: unknown): void {
    const renewal = this.#renewal;
    this.#renewal = null;
    renewal?.giveUp.abort(reason);
  }

  /**
   * Renews the token under the group's lock: the token another tab passed meanwhile, the one another tab answers with,
   * or the one the cookie trades for. The lock is held until the other tabs have the new token, so that two tabs
   * never trade one cookie.
   */
  async #renewInGroup(refused: string | null, signal: AbortSignal): Promise<string | null> {
    const tabs = this.#tabs;
    if (tabs === null) return this.#trade(signal);
    let renewed: string | null = null;
    try {
      await tabs.lead(signal, async () => {
        renewed = this.#usable(refused) ?? (await this.#ask(tabs, refused)) ?? (await this.#trade(signal));
      });
    } catch {
      // The browser refused the lock (a document without storage access): this tab trades the cookie alone.
      return this.#trade(signal);
    }
    return renewed;
  }

  /**
   * Asks the other tabs for a token: a tab that has just opened has none yet, and the token of the last renewal may
   * reach this tab after its lock does. It answers the first usable token, or null when none comes in time.
   */
  #ask(tabs: TabGroup, refused: string | null): Promise<string | null> {
    return new Promise((resolve) => {
      const timer = setTimeout(() => {
        this.#answered = null;
        resolve(null);
      }, askTimeoutMs);
      this.#answered = () => {
        const token = this.#usable(refused);
        if (token === null) return;
        clearTimeout(timer);
        this.#answered = null;
        resolve(token);
      };
      tabs.post({ kind: "ask" } satisfies SessionMessage);
    });
  }

  /** Forgets the token of a session the reader signed out of in this tab. */
  forget(): void {
    this.#token = null;
  }

  /**
   * Tells the other tabs that the reader signed out here: each forgets its token and tells who listens there
   * (`onSignedOut`). A tab of an older build, which does not know the message, forgets its token by `ended`.
   */
  tellSignedOut(): void {
    this.#tabs?.post({ kind: "ended" } satisfies SessionMessage);
    this.#tabs?.post({ kind: "signed_out" } satisfies SessionMessage);
  }

  /** Calls `listener` when the reader signs out in another tab, until the function it returns is called. */
  onSignedOut(listener: () => void): () => void {
    this.#signedOut.add(listener);
    return () => {
      this.#signedOut.delete(listener);
    };
  }

  #receive(message: SessionMessage): void {
    switch (message.kind) {
      case "token":
        // Tokens may arrive out of order; the one that expires last is the newest.
        if (this.#token === null || this.#token.expiresAt < message.expiresAt)
          this.#token = { accessToken: message.accessToken, expiresAt: message.expiresAt };
        this.#answered?.();
        break;
      case "ask":
        if (this.#token !== null && this.#usable(null) !== null)
          this.#tabs?.post({ kind: "token", ...this.#token } satisfies SessionMessage);
        break;
      case "ended":
        this.#token = null;
        break;
      case "signed_out":
        this.#token = null;
        for (const listener of this.#signedOut) listener();
        break;
    }
  }

  /** Trades the cookie for a token, until `signal` aborts: an answer that comes later changes nothing. */
  async #trade(signal: AbortSignal): Promise<string | null> {
    signal.throwIfAborted();
    const response = await orAborted(
      signal,
      this.#fetch(
        new Request(this.#server + refreshPath, {
          method: "POST",
          credentials: "same-origin",
          headers: { [refreshHeader]: "1" },
          signal,
        }),
      ),
    );
    const body: unknown = await orAborted(
      signal,
      response.json().catch(() => null),
    );
    if (response.ok && isTokens(body)) {
      this.#token = { accessToken: body.access_token, expiresAt: this.#now() + body.expires_in * 1000 };
      this.#tabs?.post({ kind: "token", ...this.#token } satisfies SessionMessage);
      return body.access_token;
    }
    this.#token = null;
    if (response.status === 400 && isError(body) && body.error === "invalid_grant") {
      this.#tabs?.post({ kind: "ended" } satisfies SessionMessage);
      return null;
    }
    throw new Error(`app-data: ${refreshPath} answered ${String(response.status)}`);
  }
}

/** What `work` gives, or a rejection with the reason of `signal` as soon as it aborts, whatever `work` does then. */
function orAborted<T>(signal: AbortSignal, work: Promise<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    const abort = () => {
      reject(signal.reason instanceof Error ? signal.reason : new Error("app-data: given up"));
    };
    if (signal.aborted) abort();
    signal.addEventListener("abort", abort, { once: true });
    work.then(resolve, reject).finally(() => {
      signal.removeEventListener("abort", abort);
    });
  });
}

const isTokens = (body: unknown): body is { access_token: string; expires_in: number } =>
  typeof body === "object" &&
  body !== null &&
  "access_token" in body &&
  typeof body.access_token === "string" &&
  "expires_in" in body &&
  typeof body.expires_in === "number";

const isError = (body: unknown): body is { error: string } =>
  typeof body === "object" && body !== null && "error" in body && typeof body.error === "string";

/** Whether a message from another tab, which may run another version of the client (ADR-0028 §14), is one it reads. */
function isSessionMessage(message: unknown): message is SessionMessage {
  if (typeof message !== "object" || message === null || !("kind" in message)) return false;
  if (message.kind === "ask" || message.kind === "ended" || message.kind === "signed_out") return true;
  return (
    message.kind === "token" &&
    "accessToken" in message &&
    typeof message.accessToken === "string" &&
    "expiresAt" in message &&
    typeof message.expiresAt === "number"
  );
}

export type SessionOptions = {
  /** The origin of the server's client API (the shell's `apiOrigin`). */
  server: string;
  /** The reader's locale, sent as Accept-Language. */
  acceptLanguage?: () => string;
  /** Sends the requests; the global `fetch` by default. */
  fetch?: (request: Request) => Promise<Response>;
  /** The tabs that share the session: the browser's tab group by default; null renews the token in this tab alone. */
  tabs?: TabGroup | null;
  /** The watch of the server, whose `fetch` sends the requests in place of `fetch`. */
  watch?: ServerWatch;
  /**
   * Gives up opening the session: what was asked is given up, no answer that comes later changes anything, and the
   * next call asks anew.
   */
  signal?: AbortSignal;
};

/**
 * Opens the browser's session: the data of the signed-in viewer, or null when the browser has no session. It rejects
 * when the server could not say (it did not answer, or answered with an error other than an invalid grant), or when
 * `signal` aborts first.
 */
export async function openSession({
  server,
  acceptLanguage,
  fetch: given = (request) => globalThis.fetch(request),
  tabs = joinTabGroup(`my:session:${server}`),
  watch,
  signal,
}: SessionOptions): Promise<AppData | null> {
  signal?.throwIfAborted();
  const fetch = watch?.fetch ?? given;
  const tokenSource = new SessionTokenSource(server, fetch, { tabs });
  const giveUp = () => {
    tokenSource.giveUpRenewal(signal?.reason);
    // The source is nobody's any more: it neither answers the other tabs nor hears them.
    tabs?.close();
  };
  signal?.addEventListener("abort", giveUp, { once: true });
  try {
    if ((await tokenSource.getAccessToken()) === null) return null;
  } finally {
    signal?.removeEventListener("abort", giveUp);
  }
  const connection = { server, tokenSource, fetch, ...(acceptLanguage === undefined ? {} : { acceptLanguage }) };
  return { ...createAppData(createClient(connection), undefined, watch), connection };
}

/**
 * How a session ended: `revoked`, the server took the revocation and ended the session; `unrevoked`, there was no
 * token to revoke with (the server had ended the token's family and refused the cookie), so nothing was sent, and the
 * session of the server's own sign-in pages, which only they can end, may still be alive.
 */
export type SessionEnd = "revoked" | "unrevoked";

/**
 * Ends the browser's session of `data`, signing out (ADR-0090 §13): revokes its access token as the web client
 * `clientId`, which ends the session on the server and deletes its cookie; without a token it sends nothing. Then it
 * closes the session in this browser (`closeSession`, with `clean`: what the caller removes of the browser). It
 * resolves with which of the two happened, and rejects, with nothing changed here, when the server did not take the
 * revocation (an error, or no answer within `signOutLimitMs`). The server may have taken a revocation whose answer did
 * not come: asked again, it ends as `revoked`, or as `unrevoked` once this tab has learned that its token ended.
 */
export async function endSession(
  data: AppData,
  clientId: string,
  clean: () => Promise<void> = () => Promise.resolve(),
): Promise<SessionEnd> {
  const limit = new AbortController();
  const timer = setTimeout(() => {
    limit.abort(new Error(`app-data: no answer within ${String(signOutLimitMs)} ms of signing out`));
  }, signOutLimitMs);
  let end: SessionEnd;
  try {
    end = await revokeSession(data, clientId, limit.signal);
  } finally {
    clearTimeout(timer);
  }
  await closeSession(data, clean);
  return end;
}

/** Revokes the access token of `data` as the web client `clientId`, unless it has none; rejects once `signal` aborts. */
async function revokeSession(data: AppData, clientId: string, signal: AbortSignal): Promise<SessionEnd> {
  const { connection, watch } = data;
  const token = await tokenToRevoke(connection?.tokenSource, signal);
  if (token === null) return "unrevoked";
  const fetch = connection?.fetch ?? watch?.fetch ?? ((request: Request) => globalThis.fetch(request));
  const response = await orAborted(
    signal,
    fetch(
      new Request((connection?.server ?? watch?.server ?? "") + revokePath, {
        method: "POST",
        credentials: "same-origin",
        body: new URLSearchParams({ client_id: clientId, token, token_type_hint: "access_token" }),
        signal,
      }),
    ),
  );
  if (!response.ok) throw new Error(`app-data: ${revokePath} answered ${String(response.status)}`);
  return "revoked";
}

/**
 * The token of `tokenSource` to revoke, renewed where it expired; null when the session has ended. Once `signal` aborts
 * it rejects, and gives up the renewal, so that the next try does not wait for the one that got no answer.
 */
async function tokenToRevoke(tokenSource: TokenSource | undefined, signal: AbortSignal): Promise<string | null> {
  // Data that connects with no token (a simulated server's) names none.
  if (tokenSource === undefined) return "";
  try {
    return await orAborted(signal, tokenSource.getAccessToken());
  } catch (error) {
    if (signal.aborted && tokenSource instanceof SessionTokenSource) tokenSource.giveUpRenewal(signal.reason);
    throw error;
  }
}

/**
 * Closes the session of `data` in this browser, with nothing asked of the server: what ending a session leaves to do
 * once the server ended it, by the revocation of `endSession` or by something else the reader did (revoking the
 * server's own web client among the authorized apps, which ends every browser's session). It forgets this tab's
 * token and closes the data (`closeData`: its cache of server data is emptied and stays empty, and the screens still
 * drawn read nothing more of a server that would refuse them), runs `clean` (what the caller removes of the browser),
 * and only then tells the other tabs that the reader signed out, so that a tab that loads anew finds the browser
 * cleaned.
 */
export async function closeSession(data: AppData, clean: () => Promise<void> = () => Promise.resolve()): Promise<void> {
  const tokenSource = data.connection?.tokenSource;
  const session = tokenSource instanceof SessionTokenSource ? tokenSource : undefined;
  session?.forget();
  // The screens stay drawn until the page loads anew: the data reads and keeps nothing for them from here on.
  closeData(data);
  await clean();
  session?.tellSignedOut();
}

/**
 * Calls `listener` when the reader signs out of the session of `data` in another tab of the browser, until the
 * function it returns is called: this tab's token is forgotten by then, its data is closed (its cache of server data
 * empty, and nothing more asked of the server), and what it shows is no session's any more. Nothing for data that is
 * no browser session's.
 */
export function onSignedOutElsewhere(data: AppData, listener: () => void): () => void {
  const tokenSource = data.connection?.tokenSource;
  if (!(tokenSource instanceof SessionTokenSource)) return () => undefined;
  return tokenSource.onSignedOut(() => {
    closeData(data);
    listener();
  });
}

/**
 * The data of a reader without a session, for what the server shows everyone (the instance, its public pages): the
 * client API without a token, through the watch of the server.
 */
export function visitorData({
  server,
  acceptLanguage,
  watch,
}: Pick<SessionOptions, "server" | "acceptLanguage" | "watch">): AppData {
  const fetch = watch?.fetch ?? ((request: Request) => globalThis.fetch(request));
  return createAppData(
    createClient({ server, fetch, ...(acceptLanguage === undefined ? {} : { acceptLanguage }) }),
    undefined,
    watch,
  );
}
