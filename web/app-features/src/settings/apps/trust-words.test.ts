// SPDX-License-Identifier: AGPL-3.0-only

// How a trust policy stands and what it is called (#4276, ADR-0090 §20): its state from its latest attempts, where a
// job with another `sub` counts only while the policy never gave a token, since anyone can run a job of an issuer that
// many share; and its name, the place on GitHub its `sub` names, or that `sub`. The words of each refusal are the
// policy's own screen's (trust.dom.test.tsx).

import type { OAuthAppTrust, OAuthAppTrustAttempt } from "@my/app-data";
import { describe, expect, test } from "bun:test";
import { githubIssuer, isStranger, issuerName, nameOf, sentences, standingOf } from "./trust-words";

/** The names of the messages with their values, in the place of their words. */
const t = ((id: string, values?: object) =>
  values === undefined ? id : `${id} ${JSON.stringify(values)}`) as unknown as Parameters<typeof nameOf>[1];

const mine = "repo:mycroblog/infra:ref:refs/heads/main";
const theirs = "repo:someone-else/fork:ref:refs/heads/main";
const lastIssued = "2026-12-01T00:00:00Z";

const attempt = (outcome: OAuthAppTrustAttempt["outcome"], subject = mine): OAuthAppTrustAttempt => ({
  outcome,
  subject,
  attempted_at: lastIssued,
});

/** A policy that accepts `mine`, with `attempts`, newest first; one that gave a token says when it last did. */
const trust = (
  attempts: OAuthAppTrustAttempt[],
  gave = attempts.some((a) => a.outcome === "issued"),
): OAuthAppTrust => ({
  id: "01900000-0000-7000-8000-000000000000",
  issuer: githubIssuer,
  subjects: [mine],
  claims: [],
  scope: "read",
  attempts,
  created_at: "2026-11-01T00:00:00Z",
  ...(gave ? { last_issued_at: lastIssued } : {}),
});

describe("the state of a policy", () => {
  test("is unused while no job came, and issued once the last one got a token", () => {
    expect(standingOf(trust([]))).toEqual({ state: "unused" });
    expect(standingOf(trust([attempt("issued"), attempt("audience")]))).toEqual({ state: "issued" });
  });

  // The attempts are of the last 14 days, `last_issued_at` of any day.
  test("is issued when its last token is older than the attempts it keeps", () => {
    expect(standingOf(trust([], true))).toEqual({ state: "issued" });
  });

  for (const outcome of ["type", "audience", "lifetime", "claim", "scope"] as const)
    test(`is refused, by the latest attempt, when that failed for ${outcome}, whether the policy gave a token before or not`, () => {
      const refused = attempt(outcome);

      expect(standingOf(trust([refused, attempt("issued")]))).toEqual({ state: "refused", attempt: refused });
      expect(standingOf(trust([refused]))).toEqual({ state: "refused", attempt: refused });
    });

  test("is refused for another sub only while the policy never gave a token", () => {
    const another = attempt("subject", theirs);

    expect(standingOf(trust([another]))).toEqual({ state: "refused", attempt: another });
    expect(standingOf(trust([another, attempt("issued")]))).toEqual({ state: "issued" });
    expect(standingOf(trust([another], true))).toEqual({ state: "issued" });
  });

  test("is the reader's own refusal, not hidden by strangers' jobs after it", () => {
    const own = attempt("audience");
    const strangers = [attempt("subject", theirs), attempt("subject", "repo:a/b:ref:refs/heads/x")];

    expect(standingOf(trust([...strangers, own, attempt("issued")]))).toEqual({ state: "refused", attempt: own });
  });

  test("is the reader's own refusal before any token too, not another sub's after it", () => {
    const own = attempt("audience");

    expect(standingOf(trust([attempt("subject", theirs), own]))).toEqual({ state: "refused", attempt: own });
  });

  test("is not touched by a stranger's job that failed before its sub was checked", () => {
    expect(standingOf(trust([attempt("audience", theirs), attempt("issued")]))).toEqual({ state: "issued" });
  });

  test("is refused for an outcome this client does not know, which a newer server may send", () => {
    // No version of the specification this client was built from has it.
    const unknown = attempt("revoked" as OAuthAppTrustAttempt["outcome"]);

    expect(standingOf(trust([unknown, attempt("issued")]))).toEqual({ state: "refused", attempt: unknown });
  });
});

test("a job is a stranger's when a policy that gave a token does not accept its sub, whatever it failed", () => {
  const another = attempt("subject", theirs);
  const early = attempt("audience", theirs);

  expect(isStranger(early, trust([early, attempt("issued")]))).toBe(true);
  expect(isStranger(another, trust([another, attempt("issued")]))).toBe(true);
  expect(isStranger(another, trust([another]))).toBe(false);
  expect(isStranger(attempt("audience"), trust([attempt("audience"), attempt("issued")]))).toBe(false);
  expect(isStranger(attempt("issued"), trust([attempt("issued")]))).toBe(false);
});

describe("the name of a policy", () => {
  const named = (subjects: string[], issuer = githubIssuer) => nameOf({ ...trust([]), issuer, subjects }, t);
  const place = (repository: string, limit: string, name: string) =>
    `settings.apps.trusts.place ${JSON.stringify({ repository, limit, name })}`;

  for (const [what, subject, title] of [
    ["a branch", mine, place("mycroblog/infra", "branch", "main")],
    ["a branch with a slash", "repo:a/b:ref:refs/heads/x/y", place("a/b", "branch", "x/y")],
    ["an environment", "repo:a/b:environment:production", place("a/b", "environment", "production")],
    ["an environment with colons", "repo:a/b:environment:eu%3Aprod%3A1", place("a/b", "environment", "eu:prod:1")],
    ["the form with IDs", "repo:a@1/b@2:environment:eu%3Aprod", place("a/b", "environment", "eu:prod")],
  ] as const)
    test(`is the place on GitHub of ${what}, without the IDs and as GitHub shows it`, () => {
      expect(named([subject])).toEqual({ title, code: false, more: 0 });
    });

  test("counts the two forms of one place once, and another value beside them as one more", () => {
    const both = [mine, "repo:mycroblog@1/infra@2:ref:refs/heads/main"];

    expect(named(both).more).toBe(0);
    expect(named([...both, "repo:mycroblog/infra:environment:production"]).more).toBe(1);
  });

  test("is the sub itself, as code, of a form we do not know and of another issuer", () => {
    expect(named(["repo:a/b:pull_request"])).toEqual({ title: "repo:a/b:pull_request", code: true, more: 0 });
    expect(named([mine, "z"], "https://ci.example")).toEqual({ title: mine, code: true, more: 1 });
  });
});

test("an issuer is called by its platform's name, or by its address without the scheme", () => {
  expect(issuerName(githubIssuer, t)).toBe('settings.apps.trusts.form.platform.choice {"platform":"github"}');
  expect(issuerName("https://ci.example/tenants/a", t)).toBe("ci.example/tenants/a");
});

test("two sentences stand a space apart, and with none after a full-width stop", () => {
  expect(sentences("One.", "Two.")).toBe("One. Two.");
  expect(sentences("一つ。", "二つ。")).toBe("一つ。二つ。");
});
