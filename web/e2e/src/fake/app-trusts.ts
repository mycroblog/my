// SPDX-License-Identifier: AGPL-3.0-only

// The fake's trust policies of the reader's OAuth apps (ADR-0090 §20): the ones an app starts with, by key, and the
// operations that list, add and delete them. The refusals are the server's, by their types and words; an issuer whose
// host ends in `.invalid` is one the server cannot read.

import type { Handlers, Refusal, Schema } from "./spec";

type Trust = Schema<"OAuthAppTrust">;
type Attempt = Schema<"OAuthAppTrustAttempt">;

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

const keys = ["working", "failing", "unused", "mistaken"] as const;
/**
 * A trust policy an app starts with: `working`, whose last job got a token, a stranger's job after it; `failing`,
 * whose job asks for the wrong audience since it last got a token; `unused`, of a cluster of the reader's own; and
 * `mistaken`, which never gave a token, since its job has another `sub` than the reader wrote.
 */
export type FakeAppTrust = (typeof keys)[number];

/** The trust policies of the reader's apps at the start: those named, as many as an app has, or a list that answers no one. */
export type FakeAppTrusts = readonly FakeAppTrust[] | "full" | "unanswered" | "failed";

const most = 10;
const reserved = ["iss", "sub", "aud", "exp", "nbf", "iat", "jti"];
const github = "https://token.actions.githubusercontent.com";

export type AppTrustsContext = {
  /** The apps the reader registered, and the trust policies those that may have some start with; none by default. */
  apps: () => readonly Schema<"OAuthApp">[];
  start: FakeAppTrusts | undefined;
  started: number;
  idAt: (ms: number, n: number) => string;
  problem: (status: number, title: string, more?: Partial<Schema<"Problem">>) => Refusal;
  notFound: () => Refusal;
  /** What is wrong with the confirmation of a request, or null. */
  confirm: (given: Schema<"CreateOAuthAppTrustRequest">) => Refusal | null;
};

/** The ID of the trust policy of `key` of the first app that starts with some, for a fake started at `started`. */
export const appTrustId = (started: number, idAt: AppTrustsContext["idAt"], key: FakeAppTrust): string =>
  idAt(started - 26 * day, 77_000 + keys.indexOf(key));

/** The trust policies of the app at `index`, each made anew. */
function samples(index: number, start: FakeAppTrusts, started: number, idAt: AppTrustsContext["idAt"]): Trust[] {
  const time = (ago: number) => new Date(started - ago).toISOString();
  const place = (repository: string, end: string) => `repo:mycroblog/${repository}:${end}`;
  const attempt = (outcome: Attempt["outcome"], subject: string, ago: number): Attempt => ({
    outcome,
    subject,
    jwt_id: `5f1c0e7a-${String(1000 + ago / hour)}`,
    attempted_at: time(ago),
  });
  const id = (n: number) => idAt(started - 26 * day, 77_000 + index * 100 + n);
  const base = { issuer: github, claims: [], scope: "write:statuses", created_at: time(26 * day) };
  const main = "ref:refs/heads/main";
  const infra = place("infra", main);
  const production = place("my", "environment:production");
  const known: Record<FakeAppTrust, Trust> = {
    working: {
      ...base,
      id: id(0),
      subjects: [infra, `repo:mycroblog@2038417/infra@918273645:${main}`],
      claims: [{ name: "repository_id", values: ["918273645"] }],
      attempts: [
        attempt("subject", `repo:someone-else/fork-of-the-infrastructure:${main}`, 2 * hour),
        attempt("issued", infra, 3 * hour),
        attempt("issued", infra, 7 * hour),
        attempt("scope", infra, 8 * hour),
        attempt("issued", infra, 9 * hour),
      ],
      last_issued_at: time(3 * hour),
    },
    failing: {
      ...base,
      id: id(1),
      subjects: [production],
      attempts: [
        attempt("audience", production, 3 * hour),
        attempt("audience", production, 4 * hour),
        attempt("lifetime", production, 6 * hour),
        attempt("issued", production, 7 * hour),
      ],
      last_issued_at: time(7 * hour),
    },
    unused: {
      ...base,
      id: id(2),
      issuer: "https://oidc.cluster.example.net/tenants/production",
      subjects: ["system:serviceaccount:announcements:publisher"],
      claims: [{ name: "kubernetes_cluster", values: ["blue", "green"] }],
      scope: "read write:statuses",
      attempts: [],
    },
    mistaken: {
      ...base,
      id: id(3),
      subjects: [place("website", main)],
      attempts: [attempt("subject", place("website", "environment:github-pages"), 3 * hour)],
    },
  };
  if (start === "unanswered" || start === "failed") return [];
  if (start !== "full") return start.map((key) => known[key]);
  const more = ["docs", "mykit", "mybot", "brand", "plugins", "a-repository-with-a-rather-long-name-for-one-line"];
  return [
    ...keys.map((key) => known[key]),
    ...more.map((repository, i) => ({
      ...known.working,
      id: id(10 + i),
      subjects: [place(repository, i % 2 === 0 ? main : "environment:release")],
      last_issued_at: time((20 + i) * hour),
    })),
  ];
}

/** The handlers of the operations of the trust policies. */
export function appTrustHandlers(c: AppTrustsContext): Handlers {
  const { problem, notFound, started, idAt } = c;
  const start = c.start ?? [];
  const held = new Map(c.apps().map((app, index) => [app.id, samples(index, start, started, idAt)]));
  let made = 0;
  const refused = (field: string, detail: string) => problem(422, "This could not be done.", { field, detail });
  const invalid = (field: string) => refused(field, "This value is not valid. Check what you entered.");

  /** What is wrong with the settings of a new trust policy of `app`, or null. */
  function fault(app: Schema<"OAuthApp">, body: Schema<"CreateOAuthAppTrustRequest">): Refusal | null {
    if (!/^https:\/\/[^\s?#]+$/.test(body.issuer))
      return refused(
        "issuer",
        "This is not an issuer address. Enter an https address without a ? or a #, such as https://gitlab.example.com.",
      );
    if (
      body.subjects.length === 0 ||
      body.subjects.length > 10 ||
      body.subjects.some((s) => s === "" || s.length > 1024)
    )
      return invalid("subjects");
    const claims = body.claims ?? [];
    if (claims.some(({ name }) => reserved.includes(name)))
      return refused(
        "claims",
        "iss, sub, aud, exp, nbf, iat and jti cannot be conditions here, because the server handles them itself. Remove them.",
      );
    if (new Set(claims.map(({ name }) => name)).size < claims.length)
      return refused(
        "claims",
        "Two conditions name the same claim. Remove one of them, and add its values to the other.",
      );
    if (
      claims.length > 10 ||
      claims.some(({ name, values }) => name === "" || values.length === 0 || values.length > 10)
    )
      return invalid("claims");
    const allowed = app.scope.split(" ");
    const wanted = (body.scope ?? "").split(" ").filter((s) => s !== "");
    // A scope is within the app's when it is one of them or under one (`write` holds `write:statuses`).
    if (!wanted.every((s) => allowed.some((a) => a === s || s.startsWith(`${a}:`))))
      return refused(
        "scope",
        "One of the scopes is not among the app's. A token can have only the scopes of its app. Remove it, or add it to the app first.",
      );
    return null;
  }

  return {
    "GET /oauth_apps/{id}/trusts": ({ params }) => {
      if (!c.apps().some((app) => app.id === params.id)) return notFound();
      if (start === "unanswered") return new Promise(() => undefined);
      if (start === "failed") return problem(500, "Internal Server Error");
      return { status: 200, body: { items: held.get(params.id) ?? [] } };
    },
    "POST /oauth_apps/{id}/trusts": ({ params, body }) => {
      const app = c.apps().find((a) => a.id === params.id);
      if (app === undefined) return notFound();
      if (app.disabled)
        return problem(409, "The server's administrators have disabled this app.", {
          type: "/api/v1/problems/oauth-app-disabled",
        });
      const wrong = fault(app, body);
      if (wrong !== null) return wrong;
      const items = held.get(app.id) ?? [];
      if (items.length >= most)
        return problem(
          409,
          "This app already has as many trust policies as an app can have. Delete one to add another.",
          {
            type: "/api/v1/problems/too-many-oauth-app-trusts",
          },
        );
      const unproved = c.confirm(body);
      if (unproved !== null) return unproved;
      if (new URL(body.issuer).hostname.endsWith(".invalid"))
        return refused(
          "issuer",
          "The server could not read the OpenID configuration of this issuer. Check the address, then try again. If the issuer is on a private network, ask the administrators to allow it.",
        );
      made += 1;
      const trust: Trust = {
        id: idAt(Date.now(), 77_500 + made),
        issuer: body.issuer,
        subjects: body.subjects,
        claims: body.claims ?? [],
        scope: body.scope === undefined || body.scope === "" ? app.scope : body.scope,
        attempts: [],
        created_at: new Date().toISOString(),
      };
      held.set(app.id, [...items, trust]);
      return { status: 201, body: trust };
    },
    "DELETE /oauth_apps/{id}/trusts/{trust_id}": ({ params }) => {
      const items = held.get(params.id) ?? [];
      const rest = items.filter((trust) => trust.id !== params.trust_id);
      if (rest.length === items.length) return notFound();
      held.set(params.id, rest);
      return { status: 204 };
    },
  };
}
