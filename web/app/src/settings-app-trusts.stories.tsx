// SPDX-License-Identifier: AGPL-3.0-only

// The trust policies of an app of the reader's (#4276, ADR-0090 §20), on the fake server (app-trusts.ts): the section
// of the app's screen in each of its states; a policy's own screen, working, refused, not used yet, and an address that
// names none; and the form of a new one, for GitHub Actions and for any other issuer, empty, filled in, with what is
// wrong under each field, refused as a whole, and back from a login provider that confirmed the reader. What the
// reader types and presses in the form the app opens through the feature's specimen (`TrustFormSpecimen`), a refusal
// as the fake answers it. The confirmations that a press opens (Confirm it's you, before a policy is deleted) are the
// parts' own, in the design system's Settings parts.

import { createAppData, createOAuthAppTrust, type CreateOAuthAppTrust } from "@my/app-data";
import { confirmationKeptKey, TrustFormSpecimen, type TrustFormOpening } from "@my/app-features";
import { createFakeApi, fakeExternalConfirmation, fakeOrigin, type FakeAppTrusts } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, screenMeta } from "./app.samples";

const own = (index: number) => `/settings/apps/{app:own:${String(index)}}`;
const app = (appTrusts: FakeAppTrusts, index = 0) => screen({ at: own(index), server: { access: { appTrusts } } });
const trust = (key: "working" | "failing" | "unused" | "mistaken") =>
  screen({ at: `${own(0)}/trusts/{trust:${key}}`, server: { access: { appTrusts: [key] } } });
const newTrust = `${own(0)}/trusts/new`;

const meta = {
  title: "Settings app trusts",
  ...screenMeta,
  parameters: { ...screenMeta.parameters, ...app([]) },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** No policy: what one is for, and Add a trust policy. */
export const Empty: Story = {};
/** One that works. */
export const One: Story = { parameters: app(["working"]) };
/** Some, with room for another. */
export const Some: Story = { parameters: app(["working", "failing", "unused"]) };
/** One whose latest attempt was refused: its mark says so, and its screen why. */
export const Failing: Story = { parameters: app(["failing"]) };
/** Ten, the most an app has: why there is no Add a trust policy. */
export const Many: Story = { parameters: app("full") };
/** While they load. */
export const Loading: Story = { parameters: app("unanswered") };
/** When they could not be read. */
export const Failed: Story = { parameters: app("failed") };
/** An app the administrators disabled: its policies to read and delete, none to add. */
export const DisabledApp: Story = { parameters: app(["working", "unused"], 2) };
/** A disabled app with no policy: no section. */
export const DisabledAppWithNone: Story = { parameters: app([], 2) };

/** A policy that works: its conditions, its attempts, a stranger's job among them, Delete. */
export const Trust: Story = { parameters: trust("working") };
/** Its latest attempt refused: the fix at the top; the fix of each other refusal once, on its newest attempt. */
export const TrustFailing: Story = { parameters: trust("failing") };
/** Never gave a token, and its job has another `sub`: the refusal counts, with that `sub` to copy. */
export const TrustMistaken: Story = { parameters: trust("mistaken") };
/** Not used yet, of an issuer that is no platform we name, with a condition of two values. */
export const TrustUnused: Story = { parameters: trust("unused") };
/** An address that names no policy of the app: the screen says so, and leads to the app. */
export const TrustMissing: Story = { parameters: screen({ at: `${own(0)}/trusts/{trust:working}` }) };

/** The form as `opening` opens it, in the app; `refuses`, with what a fake answers to what it is sent. */
const form = (
  opening: TrustFormOpening,
  refuses?: { trusts?: FakeAppTrusts; send: CreateOAuthAppTrust },
): Pick<Story, "parameters" | "loaders" | "render"> => ({
  parameters: screen({ at: newTrust }),
  loaders: [
    async ({ globals }) => {
      if (refuses === undefined) return {};
      const fake = createFakeApi({ access: { appTrusts: refuses.trusts ?? [] } });
      const locale = typeof globals["locale"] === "string" ? globals["locale"] : "en";
      const data = createAppData(
        createClient({
          server: fakeOrigin,
          retry: { disabled: true },
          fetch: fake.serve,
          acceptLanguage: () => locale,
        }),
      );
      const refused: unknown = await createOAuthAppTrust(data, fake.appId("own", 0), refuses.send, {
        kind: "external",
        token: fakeExternalConfirmation,
      }).then(
        () => undefined,
        (error: unknown) => error,
      );
      return { refused };
    },
  ],
  render: (args, context) => (
    <TrustFormSpecimen value={{ ...opening, refused: (context.loaded as { refused?: unknown }).refused }}>
      {screenMeta.render(args, context)}
    </TrustFormSpecimen>
  ),
});

/** The fields of GitHub Actions for the branch main of mycroblog/infra, without the IDs. */
const github = {
  owner: "mycroblog",
  repository: "infra",
  limit: "branch",
  name: "main",
  ownerId: "",
  repositoryId: "",
} as const;
/** A policy of a cluster of the reader's own, as the form of another platform holds it. */
const cluster = "https://oidc.cluster.example.net/tenants/production";
const publisher = "system:serviceaccount:announcements:publisher";
const other = { platform: "other", subjects: { other: publisher } } as const;
const issuers = (issuer: string) => ({
  issuer: { github: "https://token.actions.githubusercontent.com", other: issuer },
});

/** A new policy, for GitHub Actions, empty. */
export const Add: Story = { parameters: screen({ at: newTrust }) };
const withIds = { ...github, ownerId: "2038417", repositoryId: "918273645" };
/** Filled in for a branch, with the IDs: both of GitHub's forms of `sub`, and a condition on the repository's ID. */
export const AddBranch: Story = form({ draft: { github: withIds } });
/** For an environment, without the IDs, and a condition on another claim. */
export const AddEnvironment: Story = form({
  draft: {
    github: { ...github, limit: "environment", name: "production" },
    conditions: [{ key: 0, name: "repository_visibility", value: "public" }],
  },
});
/** The `sub` values changed by hand: the platform's fields leave them alone until Fill in again. */
export const AddEdited: Story = form({
  draft: { github, subjects: { github: "repo:mycroblog/infra:ref:refs/tags/v1.0.0", other: "" } },
});
/** For any other issuer: the values alone. */
export const AddOther: Story = form({ draft: { ...other, ...issuers(cluster) } });
/** Sent empty, for GitHub: what its fields need, under them, and that nothing was added before the button. */
export const AddFaults: Story = form({ sent: true });
/** Sent for another platform with an issuer that is no https address and a claim that cannot be a condition. */
export const AddFaultsOther: Story = form({
  draft: {
    ...other,
    ...issuers("http://oidc.cluster.example.net"),
    conditions: [{ key: 0, name: "aud", value: "https://my.example" }],
  },
  sent: true,
});
/** Refused by the server for an issuer it could not read. */
export const AddIssuerUnreadable: Story = form(
  { draft: { ...other, ...issuers("https://oidc.cluster.invalid") } },
  { send: { issuer: "https://oidc.cluster.invalid", subjects: [publisher] } },
);
/** Refused as a whole: the app got its tenth policy elsewhere. */
export const AddRefused: Story = form(
  { draft: { github } },
  { trusts: "full", send: { issuer: cluster, subjects: [publisher] } },
);
/** Back from GitHub, which confirmed the reader: the form as they left it, which asks to add the policy again. */
export const AddConfirmedElsewhere: Story = {
  parameters: screen({
    at: `${newTrust}#external_confirmation=${fakeExternalConfirmation}&operation=oauth_app_trust&provider={provider:github}`,
  }),
  // What the tab kept of the form as the reader left for the provider.
  beforeEach: () => {
    const key = confirmationKeptKey("oauth_app_trust");
    sessionStorage.setItem(key, JSON.stringify({ github: withIds }));
    return () => {
      sessionStorage.removeItem(key);
    };
  },
};
/** No policy for an app the administrators disabled. */
export const AddDisabledApp: Story = { parameters: screen({ at: `${own(2)}/trusts/new` }) };
