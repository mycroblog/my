// SPDX-License-Identifier: AGPL-3.0-only

// The form of a new trust policy of the reader's app (#4276, ADR-0090 §20): GitHub's fields fill in the values of
// `sub` and the condition on the repository's ID until the reader changes them by hand; the caution before the button
// says who can then act as the reader; what is wrong stands at its field, the first of which takes the focus, whether
// the form or the server found it; each way to confirm sends the policy, and a trip to a login provider keeps the
// form. The values each draft makes are trust-draft.test.ts's, the confirmation's own steps confirmation.dom.test.tsx's.

import { beforeEach, describe, expect, test } from "bun:test";
import { settingsFindings } from "@my/design-system/test/settings";
import { fakeExternalConfirmation } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { alerts, before, buttons, notAmong, write } from "../../test/apps";
import {
  closed,
  describedBy,
  dialogs,
  focused,
  focusOn,
  inOrder,
  passkeyBrowser,
  proving,
  section,
  sections,
  words,
} from "../../test/security";
import { settingsOn } from "../../test/settings";
import {
  addTrust,
  addWithPassword,
  caution,
  conditionField,
  heldTrusts,
  infra,
  trustField,
  trustForm,
} from "../../test/trusts";
import { confirmationKeptKey } from "../confirmation-kept";
import { AppTrustForm } from "./trust-form";

const github = "https://token.actions.githubusercontent.com";
const mainOfInfra = "repo:mycroblog/infra:ref:refs/heads/main";
const mainWithIds = "repo:mycroblog@2038417/infra@918273645:ref:refs/heads/main";
const withIds = { ...infra, ownerId: "2038417", repositoryId: "918273645" } as const;
/** A complete draft of a policy for an issuer that is no platform we name. */
const cluster = {
  platform: "other",
  issuer: { github, other: "https://ci.example/tenants/a" },
  subjects: { other: "system:serviceaccount:news:publisher" },
} as const;

const subjects = () => trustField("Accepted values of sub").value;
const fillIn = () => screen.queryAllByRole("button", { name: "Fill in again" });
const correct = "The trust policy was not added. Correct the marked fields, then try again.";
const onMain =
  "Anyone who can run a job on the branch main of mycroblog/infra, for example by pushing to it, can act as you with read and write:statuses until you delete this trust policy.";
const onAnyJob =
  "Anyone who can run a job this trust policy accepts can act as you with read and write:statuses until you delete this trust policy.";
const says = (sentence: string) => inOrder("Whoever can run these jobs can act as you", sentence);

/** The names of the fields marked wrong, in the order of the page: a row's fields with their row. */
const marked = () =>
  screen
    .getAllByRole("textbox")
    .filter((box) => box.getAttribute("aria-invalid") === "true")
    .map((box) => {
      const row = box.closest("[role=group]")?.getAttribute("aria-label");
      const label = (box as HTMLInputElement).labels?.[0];
      const name = label === undefined ? "" : words(label);
      return row === null || row === undefined ? name : `${row}: ${name}`;
    });
/** What is said of the value of `box`, after its hint. */
const wrongOf = (box: HTMLElement) => describedBy(box).at(-1);

// A confirmation of a login provider keeps the form in the tab.
beforeEach(() => {
  sessionStorage.clear();
});

test("the form keeps the rules of a settings screen (ADR-0110 §6)", async () => {
  await trustForm({ draft: { github: withIds } });

  expect(settingsFindings(document.body)).toEqual([]);
});

describe("GitHub's fields", () => {
  test("fill in the values of sub, in the form with names, as they are typed", async () => {
    const { user } = await trustForm();
    expect(subjects()).toBe("");
    expect(trustField("Issuer").value).toBe(github);

    await write(user, trustField("Owner"), "mycroblog");
    await write(user, trustField("Repository"), "infra");
    await write(user, trustField("Branch"), "main");

    expect(subjects()).toBe(mainOfInfra);
  });

  test("with both IDs, add the form with names and IDs, and the condition on the repository's ID", async () => {
    const { user } = await trustForm({ draft: { github: infra } });
    await write(user, trustField("Owner ID"), "2038417");
    expect(subjects()).toBe(mainOfInfra);
    expect(screen.queryAllByRole("group", { name: "Condition 1" })).toHaveLength(0);

    await write(user, trustField("Repository ID"), "918273645");

    expect(subjects()).toBe(`${mainOfInfra}\n${mainWithIds}`);
    expect([conditionField(1, "Claim").value, conditionField(1, "Value").value]).toEqual([
      "repository_id",
      "918273645",
    ]);
  });

  test("limited to an environment, name the environment, a colon in it as %3A", async () => {
    const { user } = await trustForm({ draft: { github: infra } });

    await user.click(screen.getByText("Environment", { exact: true }));
    await write(user, trustField("Environment"), "eu:prod");

    expect(subjects()).toBe("repo:mycroblog/infra:environment:eu%3Aprod");
  });

  test("for another platform, are gone, and nothing of GitHub is filled in", async () => {
    const { user } = await trustForm({ draft: { github: withIds } });

    await user.click(screen.getByText("Another platform", { exact: true }));

    expect(screen.queryAllByRole("textbox", { name: "Owner" })).toHaveLength(0);
    expect([trustField("Issuer").value, subjects()]).toEqual(["", ""]);
    expect(screen.queryAllByRole("group", { name: "Condition 1" })).toHaveLength(0);
  });
});

describe("a value the reader changed by hand", () => {
  test("the values of sub stay as written while GitHub's fields change, until Fill in again", async () => {
    const { user } = await trustForm({ draft: { github: infra } });
    expect(fillIn()).toHaveLength(0);
    await write(user, trustField("Accepted values of sub"), "repo:mycroblog/infra:ref:refs/tags/v1");

    await write(user, trustField("Branch"), "next");

    expect(subjects()).toBe("repo:mycroblog/infra:ref:refs/tags/v1");
    const [again] = fillIn();
    if (again === undefined) throw new Error("test: nothing fills in the values again");
    await user.click(again);
    expect(subjects()).toBe("repo:mycroblog/infra:ref:refs/heads/next");
    expect(fillIn()).toHaveLength(0);
  });

  test("the condition on repository_id, edited, stays as written while the ID changes, until Fill in again", async () => {
    const { user } = await trustForm({ draft: { github: withIds } });
    await write(user, conditionField(1, "Value"), "1");

    await write(user, trustField("Repository ID"), "555");

    expect(conditionField(1, "Value").value).toBe("1");
    const [again] = fillIn();
    if (again === undefined) throw new Error("test: nothing fills in the values again");
    await user.click(again);
    expect(conditionField(1, "Value").value).toBe("555");
  });

  test("the condition on repository_id, removed, stays away while the ID changes, until Fill in again", async () => {
    const { user } = await trustForm({ draft: { github: withIds } });
    await user.click(screen.getByRole("button", { name: "Remove condition 1" }));
    expect(focused()).not.toBe("nothing");

    await write(user, trustField("Repository ID"), "555");

    expect(screen.queryAllByRole("group", { name: "Condition 1" })).toHaveLength(0);
    const [again] = fillIn();
    if (again === undefined) throw new Error("test: nothing fills in the values again");
    await user.click(again);
    expect(conditionField(1, "Value").value).toBe("555");
  });
});

describe("the caution", () => {
  test("names the branch, the repository and the scopes as they are typed", async () => {
    const { user } = await trustForm();
    expect(words(caution())).toMatch(says(onAnyJob));

    await write(user, trustField("Owner"), "mycroblog");
    await write(user, trustField("Repository"), "infra");
    await write(user, trustField("Branch"), "main");
    expect(words(caution())).toMatch(says(onMain));

    await write(user, trustField("Scopes"), "write:statuses");
    expect(words(caution())).toMatch(
      says(
        "Anyone who can run a job on the branch main of mycroblog/infra, for example by pushing to it, can act as you with write:statuses until you delete this trust policy.",
      ),
    );
  });

  test("names the environment as it is typed, with its colon", async () => {
    await trustForm({ draft: { github: { ...infra, limit: "environment", name: "eu:prod" }, scope: "read" } });

    expect(words(caution())).toMatch(
      says(
        "Anyone who can run a job in the environment eu:prod of mycroblog/infra can act as you with read until you delete this trust policy.",
      ),
    );
  });

  test("names no branch once the values of sub were edited by hand, and names it again once they are filled in", async () => {
    const { user } = await trustForm({ draft: { github: infra } });

    await write(user, trustField("Accepted values of sub"), "repo:mycroblog/infra:pull_request");

    expect(words(caution())).toMatch(says(onAnyJob));
    for (const again of fillIn()) await user.click(again);
    expect(words(caution())).toMatch(says(onMain));
  });

  test("names no branch once the issuer was edited by hand", async () => {
    const { user } = await trustForm({ draft: { github: infra } });
    expect(words(caution())).toMatch(says(onMain));

    await write(user, trustField("Issuer"), "https://ci.example");

    expect(words(caution())).not.toContain("main");
    expect(words(caution())).not.toContain("mycroblog/infra");
  });

  test("for another platform, says who can act by the issuer as it is typed, or by this issuer while there is none", async () => {
    const who = (issuer: string) =>
      says(
        `Anyone who can get an ID token with one of these values of sub from ${issuer} can act as you with read until you delete this trust policy.`,
      );
    const { user } = await trustForm({ draft: { ...cluster, scope: "read" } });
    expect(words(caution())).toMatch(who("ci.example/tenants/a"));

    await write(user, trustField("Issuer"), "");

    expect(words(caution())).toMatch(who("this issuer"));
  });

  test("stands directly before the button that adds, as it is read", async () => {
    await trustForm({ draft: { github: infra } });

    const part = caution();
    expect(before(part, addTrust())).toBe(true);
    // Everything else the reader reads or fills in stands before the caution.
    const between = [...screen.getByRole("main").querySelectorAll("*")].filter(
      (element) =>
        before(part, element) &&
        !part.contains(element) &&
        before(element, addTrust()) &&
        !element.contains(addTrust()) &&
        words(element) !== "",
    );
    // The submit bar says its first sentence again, as what the button describes itself with.
    expect(between.map(words)).toEqual(["Whoever can run these jobs can act as you"]);
    expect(addTrust().getAttribute("aria-describedby")).toBe(between[0]?.id ?? "");
    expect(sections().at(-1)).toBe("Whoever can run these jobs can act as you");
  });
});

describe("what is wrong with the form", () => {
  for (const [what, opening, fields, first, sentence] of [
    ["sent empty", {}, ["Owner", "Repository", "Branch"], "Owner", "Enter the owner."],
    [
      "without the repository and the branch",
      { draft: { github: { ...infra, repository: "", name: "" } } },
      ["Repository", "Branch"],
      "Repository",
      "Enter the repository.",
    ],
    [
      "with the owner's ID alone",
      { draft: { github: { ...infra, ownerId: "2038417" } } },
      ["Repository ID"],
      "Repository ID",
      "Enter both the owner ID and the repository ID, or leave both empty.",
    ],
    [
      "for another platform, sent empty",
      { draft: { platform: "other" } },
      ["Issuer", "Accepted values of sub"],
      "Issuer",
      "Enter the issuer.",
    ],
    [
      "without a value of sub",
      { draft: { ...cluster, subjects: { other: "" } } },
      ["Accepted values of sub"],
      "Accepted values of sub",
      "Enter at least one value of sub.",
    ],
    ["without scopes", { draft: { github: infra, scope: "" } }, ["Scopes"], "Scopes", "Enter at least one scope."],
  ] as const)
    test(`${what}, is said at each field, the first takes the focus, the form says before its button that nothing was added, and nothing is asked or sent`, async () => {
      const { user, requests, sent } = await trustForm(opening);
      const asked = requests.length;

      await user.click(addTrust());

      await focusOn(trustField(first));
      expect(marked()).toEqual([...fields]);
      expect(wrongOf(trustField(first))).toBe(sentence);
      expect(alerts()).toEqual([correct]);
      expect(before(screen.getByRole("alert"), addTrust())).toBe(true);
      expect(dialogs()).toHaveLength(0);
      expect(sent.seen).toHaveLength(0);
      expect(requests.slice(asked)).toEqual([]);
    });

  test("in a condition, is said at the half of its row, which takes the focus", async () => {
    const { user, sent } = await trustForm({
      draft: {
        github: infra,
        conditions: [
          { key: 0, name: "ref_type", value: "branch" },
          { key: 1, name: "aud", value: "https://my.example" },
          { key: 2, name: "ref_type", value: "" },
        ],
      },
    });

    await user.click(addTrust());

    await focusOn(conditionField(2, "Claim"));
    expect(marked()).toEqual(["Condition 2: Claim", "Condition 3: Value"]);
    expect(wrongOf(conditionField(2, "Claim"))).toBe("This claim cannot be a condition. Enter another claim.");
    expect(alerts()).toEqual([correct]);
    expect(sent.seen).toHaveLength(0);
  });

  test("goes from a field once it is corrected", async () => {
    const { user } = await trustForm({ draft: { github: { ...infra, owner: "", name: "" } } });
    await user.click(addTrust());
    await focusOn(trustField("Owner"));

    await write(user, trustField("Owner"), "mycroblog");

    expect(marked()).toEqual(["Branch"]);
  });
});

describe("Add a trust policy", () => {
  test("confirms who the reader is, sends the policy with one claim of several rows as one entry, and goes back to the app", async () => {
    const { user, fake, id, address, sent } = await trustForm({ draft: { github: withIds } });
    await user.click(screen.getByRole("button", { name: "Add a condition" }));
    await write(user, conditionField(2, "Claim"), "ref_type");
    await write(user, conditionField(2, "Value"), "branch");
    await user.click(screen.getByRole("button", { name: "Add a condition" }));
    await write(user, conditionField(3, "Claim"), "ref_type");
    await write(user, conditionField(3, "Value"), "tag");
    await write(user, trustField("Scopes"), "write:statuses");

    await user.click(addTrust());

    const dialog = await proving();
    expect(words(dialog)).toContain("To add a trust policy, confirm it's you.");
    expect(sent.seen).toHaveLength(0);
    await user.type(within(dialog).getByLabelText("Current password"), "demo-password-yuki");
    await user.click(within(dialog).getByRole("button", { name: "Confirm" }));

    await waitFor(() => {
      if (address.backs === 0) throw new Error("test: the screen did not go back yet");
    });
    expect(address.backs).toBe(1);
    const policy = {
      issuer: github,
      subjects: [mainOfInfra, mainWithIds],
      claims: [
        { name: "repository_id", values: ["918273645"] },
        { name: "ref_type", values: ["branch", "tag"] },
      ],
      scope: "write:statuses",
    };
    expect(sent.seen.map((s) => s.body)).toEqual([{ ...policy, password: "demo-password-yuki" }]);
    expect(await heldTrusts(fake, id)).toMatchObject([policy]);
  });

  test("with a passkey, sends the passkey in the password's place", async () => {
    passkeyBrowser();
    const { user, sent, address } = await trustForm({ draft: cluster }, { password: false });
    await user.click(addTrust());

    await user.click(within(await proving()).getByRole("button", { name: "Use a passkey" }));

    await waitFor(() => {
      if (address.backs === 0) throw new Error("test: the screen did not go back yet");
    });
    const [body] = sent.seen.map((s) => s.body);
    expect(body?.passkey?.credential["id"]).toBe("AQID");
    expect(body?.password).toBeUndefined();
  });

  test("Cancel of the confirmation sends nothing and leaves the form as it was", async () => {
    const { user, sent, address } = await trustForm({ draft: { github: infra } });
    await user.click(addTrust());

    await user.click(within(await proving()).getByRole("button", { name: "Cancel" }));

    await closed();
    expect(sent.seen).toHaveLength(0);
    expect(address.backs).toBe(0);
    expect(subjects()).toBe(mainOfInfra);
  });
});

describe("a policy the server refuses", () => {
  const unprocessable = {
    type: "about:blank",
    title: "This could not be done.",
    status: 422,
    detail: "The server says why.",
  } as const;
  /** The form with GitHub's `fields`, on a server that answers what it sends with `problem`. */
  async function refusedForm(
    fields: typeof infra | typeof withIds,
    problem: { type: string; title: string; status: number; field?: string; detail?: string },
  ) {
    return trustForm(
      { draft: { github: fields } },
      {},
      {
        before: ({ fake }) => {
          fake.script("POST /oauth_apps/{id}/trusts", { fail: problem });
        },
      },
    );
  }

  test("for an issuer it could not read, says so at the issuer, in its words, which takes the focus, and keeps the form", async () => {
    const { user, address } = await trustForm({
      draft: { ...cluster, issuer: { github, other: "https://ci.invalid" } },
    });

    await addWithPassword(user);

    await focusOn(trustField("Issuer"));
    expect(marked()).toEqual(["Issuer"]);
    expect(wrongOf(trustField("Issuer"))).toBe(
      "The server could not read the OpenID configuration of this issuer. Check the address, then try again. If the issuer is on a private network, ask the administrators to allow it.",
    );
    expect(alerts()).toEqual([correct]);
    expect(address.backs).toBe(0);
    expect(subjects()).toBe("system:serviceaccount:news:publisher");
  });

  for (const [field, name] of [
    ["subjects", "Accepted values of sub"],
    ["scope", "Scopes"],
  ] as const)
    test(`for its ${field}, says so at the field, in the server's words, which takes the focus`, async () => {
      const { user } = await refusedForm(infra, { ...unprocessable, field });

      await addWithPassword(user);

      await focusOn(trustField(name));
      expect(marked()).toEqual([name]);
      expect(wrongOf(trustField(name))).toBe("The server says why.");
      expect(alerts()).toEqual([correct]);
    });

  test("for its claims, says so among the conditions, in the server's words, with the focus there", async () => {
    const { user } = await refusedForm(withIds, { ...unprocessable, field: "claims" });

    await addWithPassword(user);

    const part = section("Other conditions");
    await waitFor(() => {
      if (!words(part).includes("The server says why.")) throw new Error("test: the conditions say nothing yet");
    });
    await waitFor(() => {
      if (!part.contains(document.activeElement)) throw new Error(`test: the focus is on ${focused()}`);
    });
    expect(alerts()).toEqual([correct]);
  });

  test("because the app already has ten, says so before the button, in the server's words, and keeps the form", async () => {
    const { user, address } = await trustForm({ draft: { github: infra } }, { appTrusts: "full" });

    await addWithPassword(user);

    await waitFor(() => {
      if (alerts().length === 0) throw new Error("test: the screen says nothing yet");
    });
    expect(alerts()).toEqual([
      "This app already has as many trust policies as an app can have. Delete one to add another.",
    ]);
    expect(before(screen.getByRole("alert"), addTrust())).toBe(true);
    expect(marked()).toEqual([]);
    expect(address.backs).toBe(0);
    expect(subjects()).toBe(mainOfInfra);
  });

  // The administrators disabled the app after the form opened.
  test("because the app was disabled meanwhile, says so before the button, in the server's words", async () => {
    const title = "The server's administrators have disabled this app.";
    const { user, address } = await refusedForm(infra, {
      type: "/api/v1/problems/oauth-app-disabled",
      title,
      status: 409,
    });

    await addWithPassword(user);

    await waitFor(() => {
      if (alerts().length === 0) throw new Error("test: the screen says nothing yet");
    });
    expect(alerts()).toEqual([title]);
    expect(address.backs).toBe(0);
  });

  test("for too many wrong confirmations (429), stays in the confirmation, in the server's words", async () => {
    const title = "Too many attempts. Try again in an hour.";
    const { user, address } = await refusedForm(infra, { type: "about:blank", title, status: 429 });
    await user.click(addTrust());
    const dialog = await proving();
    await user.type(within(dialog).getByLabelText("Current password"), "demo-password-yuki");

    await user.click(within(dialog).getByRole("button", { name: "Confirm" }));

    expect(words(await within(dialog).findByRole("alert"))).toBe(title);
    expect(address.backs).toBe(0);
  });
});

describe("a login provider's confirmation", () => {
  const kept = () => sessionStorage.getItem(confirmationKeptKey("oauth_app_trust"));

  test("asks for the way to the provider for this operation and back to this form, and keeps the form in the tab, without a password typed before it", async () => {
    const { user, fake, id, address, sent } = await trustForm({ draft: { github: withIds } });
    const begun = fake.script("POST /linked_identities/confirmation");
    await write(user, trustField("Scopes"), "read");
    await user.click(addTrust());
    const dialog = await proving();
    await user.type(within(dialog).getByLabelText("Current password"), "a-secret-typed-first");

    await user.click(within(dialog).getByRole("button", { name: "Continue with GitHub instead" }));
    await user.click(await within(dialog).findByRole("button", { name: "Continue with GitHub" }));

    await waitFor(() => {
      if (address.left.length === 0) throw new Error("test: the app did not leave yet");
    });
    expect(begun.seen.map((s) => s.body)).toEqual([
      {
        provider_id: fake.loginProviderId("github"),
        operation: "oauth_app_trust",
        return_to: `/settings/apps/${id}/trusts/new`,
      },
    ]);
    expect(sent.seen).toHaveLength(0);
    expect(kept()).toContain("918273645");
    expect(JSON.stringify(Object.values(sessionStorage))).not.toContain("a-secret-typed-first");
    expect(kept()).not.toContain("password");
  });

  test("back from the provider, the form is as the reader left it, says to add the policy again, and sends it with the confirmation, asking nothing more", async () => {
    sessionStorage.setItem(
      confirmationKeptKey("oauth_app_trust"),
      JSON.stringify({ github: withIds, conditions: [{ key: 0, name: "ref_type", value: "branch" }], scope: "read" }),
    );
    const { user, fake, address, sent } = await trustForm(
      {},
      {},
      {
        fragment: (server) =>
          `external_confirmation=${fakeExternalConfirmation}&operation=oauth_app_trust&provider=${server.loginProviderId("github")}`,
      },
    );
    expect(trustField("Owner").value).toBe("mycroblog");
    expect(subjects()).toBe(`${mainOfInfra}\n${mainWithIds}`);
    expect(trustField("Scopes").value).toBe("read");
    expect(address.fragmentsRead).toBe(1);
    expect(words(screen.getByRole("main"))).toContain(
      "You confirmed it's you with GitHub. Repeat what you started: this time you are not asked to confirm.",
    );

    await user.click(addTrust());

    await waitFor(() => {
      if (address.backs === 0) throw new Error("test: the screen did not go back yet");
    });
    expect(dialogs()).toHaveLength(0);
    const [body] = sent.seen.map((s) => s.body);
    expect(body?.external_confirmation).toBe(fakeExternalConfirmation);
    expect(body?.claims).toContainEqual({ name: "ref_type", values: ["branch"] });
    expect(body?.claims).toContainEqual({ name: "repository_id", values: ["918273645"] });
    expect(body?.scope).toBe("read");
    expect((await heldTrusts(fake, fake.appId("own", 0))).length).toBe(1);
  });
});

describe("no form", () => {
  /** The screen of the app at `index` of the reader's, or of an app the server does not know. */
  async function drawn(index: number | undefined) {
    let id = "01900000-0000-7000-8000-000000000000";
    return settingsOn({}, (address) => <AppTrustForm id={id} {...address} />, {
      before: ({ fake }) => {
        if (index !== undefined) id = fake.appId("own", index);
      },
    });
  }

  test("for an app the administrators disabled, which the screen says in its place", async () => {
    await drawn(2);

    await screen.findByRole("region", { name: "The server's administrators have disabled this app" });
    expect(screen.queryAllByRole("textbox")).toHaveLength(0);
    expect(buttons()).toEqual(["Old importer"]);
  });

  test("for an address that names no app of the reader's", async () => {
    await drawn(undefined);

    expect(words(await screen.findByRole("alert"))).toMatch(notAmong);
    expect(screen.queryAllByRole("textbox")).toHaveLength(0);
  });
});
