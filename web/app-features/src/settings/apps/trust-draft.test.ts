// SPDX-License-Identifier: AGPL-3.0-only

// What the form of a new trust policy makes of what the reader typed (#4276, ADR-0090 §20): GitHub's values of `sub`
// for a branch or an environment, in its form with names and, with both IDs, in its form with names and IDs too, with
// the condition on the repository's ID that comes with them; that what the reader changed by hand is not filled in
// again until they ask; what the server is sent; and what is wrong before it is. What the form shows of it is
// trust-form.dom.test.tsx's.

import { oAuthAppTrustLimits, reservedTrustClaims } from "@my/app-data";
import { describe, expect, test } from "bun:test";
import {
  conditionsOf,
  faultsOf,
  fillsSubjects,
  filledKey,
  keptDraft,
  newDraft,
  noFaults,
  refilled,
  requestOf,
  stillWrong,
  subjectsText,
  withCondition,
  type GitHubFields,
  type TrustDraft,
} from "./trust-draft";

const github = "https://token.actions.githubusercontent.com";

/** The names of the messages in the place of their words: which field is wrong is this file's, its words the form's. */
const t = ((id: string) => id) as unknown as Parameters<typeof faultsOf>[1];

/** The draft of a policy for the branch main of mycroblog/infra, with `fields` of GitHub's over it. */
const draft = (fields: Partial<GitHubFields> = {}, more: Partial<TrustDraft> = {}): TrustDraft => {
  const fresh = newDraft("read write:statuses");
  return {
    ...fresh,
    ...more,
    github: { ...fresh.github, owner: "mycroblog", repository: "infra", name: "main", ...fields },
  };
};
const ids = { ownerId: "2038417", repositoryId: "918273645" } as const;

/** The draft of a policy of an issuer that is no platform we name. */
const other = (issuer: string, subjects: string): TrustDraft => {
  const fresh = newDraft("read");
  return {
    ...fresh,
    platform: "other",
    issuer: { ...fresh.issuer, other: issuer },
    subjects: { ...fresh.subjects, other: subjects },
  };
};

const conditions = (...rows: readonly (readonly [name: string, value: string])[]) =>
  rows.map(([name, value], key) => ({ key, name, value }));

describe("the values of sub for GitHub Actions", () => {
  for (const [what, fields, subjects] of [
    ["a branch, without the IDs", {}, ["repo:mycroblog/infra:ref:refs/heads/main"]],
    ["a branch with a slash", { name: "release/1.0" }, ["repo:mycroblog/infra:ref:refs/heads/release/1.0"]],
    [
      "a branch, with both IDs",
      ids,
      ["repo:mycroblog/infra:ref:refs/heads/main", "repo:mycroblog@2038417/infra@918273645:ref:refs/heads/main"],
    ],
    [
      "an environment, without the IDs",
      { limit: "environment", name: "production" },
      ["repo:mycroblog/infra:environment:production"],
    ],
    [
      "an environment, with both IDs",
      { limit: "environment", name: "production", ...ids },
      ["repo:mycroblog/infra:environment:production", "repo:mycroblog@2038417/infra@918273645:environment:production"],
    ],
    [
      "an environment with colons, each written %3A",
      { limit: "environment", name: "eu:prod:1", ...ids },
      [
        "repo:mycroblog/infra:environment:eu%3Aprod%3A1",
        "repo:mycroblog@2038417/infra@918273645:environment:eu%3Aprod%3A1",
      ],
    ],
    [
      "values with spaces around them",
      {
        owner: " mycroblog ",
        repository: "\tinfra ",
        name: " main ",
        ownerId: " 2038417 ",
        repositoryId: " 918273645",
      },
      ["repo:mycroblog/infra:ref:refs/heads/main", "repo:mycroblog@2038417/infra@918273645:ref:refs/heads/main"],
    ],
    // One ID makes no value of the form with IDs, which has both.
    ["the owner's ID alone", { ownerId: "2038417" }, ["repo:mycroblog/infra:ref:refs/heads/main"]],
    ["the repository's ID alone", { repositoryId: "918273645" }, ["repo:mycroblog/infra:ref:refs/heads/main"]],
  ] as const satisfies readonly (readonly [string, Partial<GitHubFields>, readonly string[]])[])
    test(what, () => {
      expect(subjectsText(draft(fields)).split("\n")).toEqual([...subjects]);
      expect(requestOf(draft(fields)).subjects).toEqual([...subjects]);
    });

  for (const field of ["owner", "repository", "name"] as const)
    test(`are none while the ${field} is empty`, () => {
      expect(subjectsText(draft({ [field]: " " }))).toBe("");
    });
});

describe("the condition on repository_id", () => {
  test("comes with both IDs, its value without the spaces around it", () => {
    const both = draft({ ownerId: "2038417", repositoryId: " 918273645 " });

    expect(conditionsOf(both)).toEqual([{ key: filledKey, name: "repository_id", value: "918273645" }]);
    expect(requestOf(both).claims).toEqual([{ name: "repository_id", values: ["918273645"] }]);
  });

  test("does not come with one ID, or for another platform", () => {
    expect(conditionsOf(draft({ ownerId: "2038417" }))).toEqual([]);
    expect(conditionsOf(draft({ repositoryId: "918273645" }))).toEqual([]);
    expect(conditionsOf(draft(ids, { platform: "other" }))).toEqual([]);
  });

  test("edited, stays as the reader wrote it whatever the IDs become, until it is filled in again", () => {
    const edited = withCondition(draft(ids), filledKey, { name: "repository_id", value: "1" });
    const later = { ...edited, github: { ...edited.github, repositoryId: "555" } };

    expect(requestOf(later).claims).toEqual([{ name: "repository_id", values: ["1"] }]);
    expect(requestOf(refilled(later)).claims).toEqual([{ name: "repository_id", values: ["555"] }]);
  });

  test("removed, stays away whatever the IDs become, until it is filled in again", () => {
    const removed = withCondition(draft(ids), filledKey, undefined);
    const later = { ...removed, github: { ...removed.github, repositoryId: "555" } };

    expect(conditionsOf(later)).toEqual([]);
    expect(requestOf(refilled(later)).claims).toEqual([{ name: "repository_id", values: ["555"] }]);
  });

  test("a condition of the reader's own that is changed or removed leaves the filled one following the IDs", () => {
    const own = draft(ids, { conditions: conditions(["ref_type", "branch"]) });
    const changed = withCondition(own, 0, { name: "ref_type", value: "tag" });
    const later = { ...changed, github: { ...changed.github, repositoryId: "555" } };

    expect(requestOf(later).claims).toContainEqual({ name: "repository_id", values: ["555"] });
    expect(requestOf(later).claims).toContainEqual({ name: "ref_type", values: ["tag"] });
    expect(requestOf(withCondition(later, 0, undefined)).claims).toEqual([{ name: "repository_id", values: ["555"] }]);
  });
});

describe("the values of sub changed by hand", () => {
  const edited = draft({}, { subjects: { github: "repo:mycroblog/infra:ref:refs/tags/v1", other: "" } });

  test("stay as written whatever GitHub's fields become, until they are filled in again", () => {
    const later = { ...edited, github: { ...edited.github, name: "next" } };

    expect(fillsSubjects(draft())).toBe(true);
    expect(fillsSubjects(later)).toBe(false);
    expect(requestOf(later).subjects).toEqual(["repo:mycroblog/infra:ref:refs/tags/v1"]);
    expect(fillsSubjects(refilled(later))).toBe(true);
    expect(requestOf(refilled(later)).subjects).toEqual(["repo:mycroblog/infra:ref:refs/heads/next"]);
  });

  test("are sent one a line, without the empty lines and the spaces around them", () => {
    expect(requestOf(other("https://ci.example", "\n a \n\n\tb\n")).subjects).toEqual(["a", "b"]);
  });
});

describe("what the server is sent", () => {
  test("one claim in several rows is one entry with each of its values, once each, in their order", () => {
    const rows = conditions(
      ["environment", "blue"],
      ["ref_type", "branch"],
      [" environment ", " green "],
      ["environment", "blue"],
    );

    expect(requestOf(draft({}, { conditions: rows })).claims).toEqual([
      { name: "environment", values: ["blue", "green"] },
      { name: "ref_type", values: ["branch"] },
    ]);
  });

  test("the issuer without the spaces around it, and the scopes a space apart", () => {
    const sent = requestOf({ ...other(" https://ci.example/a ", "s"), scope: "  read   write:statuses " });

    expect([sent.issuer, sent.scope]).toEqual(["https://ci.example/a", "read write:statuses"]);
  });

  test("GitHub's issuer for GitHub Actions", () => {
    expect(requestOf(draft()).issuer).toBe(github);
  });
});

describe("what is wrong before anything is sent", () => {
  /** The fields a draft is wrong in, and the rows of its conditions with which half of each. */
  const wrong = (given: TrustDraft) => {
    const { fields, conditions: rows } = faultsOf(given, t);
    return [Object.keys(fields).sort(), [...rows].map(([key, { of }]) => [key, of])];
  };

  test("nothing, in a complete draft of either platform", () => {
    expect(wrong(draft())).toEqual([[], []]);
    expect(wrong(draft(ids))).toEqual([[], []]);
    expect(wrong(other(" https://ci.example/tenants/a ", "s"))).toEqual([[], []]);
  });

  for (const [what, fields, names] of [
    ["each of GitHub's fields left empty", { owner: "", repository: " ", name: "" }, ["name", "owner", "repository"]],
    ["an owner or a repository with a slash", { owner: "a/b", repository: "c/d" }, ["owner", "repository"]],
    ["the owner's ID without the repository's", { ownerId: "1" }, ["repositoryId"]],
    ["the repository's ID without the owner's", { repositoryId: "1" }, ["ownerId"]],
    ["IDs that are no numbers", { ownerId: "mycroblog", repositoryId: "1 2" }, ["ownerId", "repositoryId"]],
  ] as const)
    test(what, () => {
      expect(wrong(draft(fields))).toEqual([[...names], []]);
    });

  for (const issuer of ["", "nonsense", "http://ci.example", "https://ci.example?a=1", "https://ci.example#a"])
    test(`the issuer "${issuer}"`, () => {
      expect(wrong(other(issuer, "s"))).toEqual([["issuer"], []]);
    });

  test("no value of sub, or more than the server takes", () => {
    const many = (count: number) => Array.from({ length: count }, (_, i) => `s${String(i)}`).join("\n");

    expect(wrong(other("https://ci.example", " \n"))).toEqual([["subjects"], []]);
    expect(wrong(other("https://ci.example", many(oAuthAppTrustLimits.values)))).toEqual([[], []]);
    expect(wrong(other("https://ci.example", many(oAuthAppTrustLimits.values + 1)))).toEqual([["subjects"], []]);
  });

  test("no scope", () => {
    expect(wrong(draft({}, { scope: " " }))).toEqual([["scope"], []]);
  });

  test("a condition without a claim or without a value, each at its half", () => {
    expect(wrong(draft({}, { conditions: conditions(["", "a"], ["ref_type", " "], ["ref_type", "branch"]) }))).toEqual([
      [],
      [
        [0, "name"],
        [1, "value"],
      ],
    ]);
  });

  for (const claim of reservedTrustClaims)
    test(`a condition on ${claim}, which the server checks itself`, () => {
      expect(wrong(draft({}, { conditions: conditions([claim, "a"]) }))).toEqual([[], [[0, "name"]]]);
    });
});

describe("the faults marked in the form", () => {
  test("go as each is corrected, and one that was not marked does not come before the next press", () => {
    const marked = faultsOf(draft({ owner: "", repository: "" }), t);
    const corrected = draft({ owner: "mycroblog", repository: "", name: "" });

    const left = stillWrong(marked, faultsOf(corrected, t));

    expect(Object.keys(left.fields)).toEqual(["repository"]);
    expect(stillWrong(noFaults, faultsOf(corrected, t))).toEqual(noFaults);
  });
});

describe("what the tab kept of the form", () => {
  test("is laid over a new form, whose other values stay", () => {
    const left = draft(ids, { conditions: conditions(["ref_type", "branch"]), scope: "read" });

    expect(keptDraft(JSON.stringify(left), newDraft("read write:statuses"))).toEqual(left);
  });

  for (const kept of [undefined, "", "{", "null", "3"])
    test(`${kept === undefined ? "nothing" : `"${kept}"`} is a new form`, () => {
      const fresh = newDraft("read");

      expect(keptDraft(kept, fresh)).toEqual(fresh);
    });
});
