// SPDX-License-Identifier: AGPL-3.0-only

// The trust policies of an app for their tests (#4276): the policies the fake server holds of the reader's app, the
// form of a new one drawn with a draft, its fields by their labels, and what a complete draft says.

import type { OAuthAppTrust } from "@my/app-data";
import type { FakeApi } from "@my/e2e/fake";
import { screen, within } from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";
import { AppTrustForm, TrustFormSpecimen, type TrustFormOpening } from "../settings/apps/trust-form";
import { atRest, closed, heldBy, proving, section } from "./security";
import { settingsOn, type Access, type Given } from "./settings";

/** The reader's app the tests give trust policies, by its place in the fake's list: the confidential "Morning bot". */
export const morningBot = 0;

/** The trust policies the fake server holds of the reader's app `id`. */
export const heldTrusts = async (fake: FakeApi, id: string): Promise<OAuthAppTrust[]> =>
  (await heldBy<{ items: OAuthAppTrust[] }>(fake, `/oauth_apps/${id}/trusts`)).items;

/** GitHub's fields for the branch main of mycroblog/infra, without the IDs. */
export const infra = {
  owner: "mycroblog",
  repository: "infra",
  limit: "branch",
  name: "main",
  ownerId: "",
  repositoryId: "",
} as const;

/** The field labelled `name` of the form. */
export const trustField = (name: string) =>
  screen.getByRole<HTMLInputElement | HTMLTextAreaElement>("textbox", { name });

/** The button that sends the form. */
export const addTrust = () => screen.getByRole("button", { name: "Add a trust policy" });

/** The section that says who can act as the reader. */
export const caution = () => section("Whoever can run these jobs can act as you");

/** The half labelled `half` of the condition at `n`, counted from 1. */
export const conditionField = (n: number, half: "Claim" | "Value") =>
  within(screen.getByRole("group", { name: `Condition ${String(n)}` })).getByRole<HTMLInputElement>("textbox", {
    name: half,
  });

/** The form of a new trust policy of the reader's first app, as `opening` opens it, once it is at rest. */
export async function trustForm(opening: TrustFormOpening = {}, access: Access = {}, given: Given = {}) {
  let id = "";
  const on = await settingsOn(
    access,
    (address) => (
      <TrustFormSpecimen value={opening}>
        <AppTrustForm id={id} {...address} />
      </TrustFormSpecimen>
    ),
    {
      ...given,
      before: (server) => {
        id = server.fake.appId("own", morningBot);
        given.before?.(server);
      },
    },
  );
  await screen.findByRole("textbox", { name: "Scopes" });
  await atRest(on);
  return { ...on, id, sent: on.fake.script("POST /oauth_apps/{id}/trusts") };
}

/** Sends the form and confirms with yuki's password. */
export async function addWithPassword(user: UserEvent): Promise<void> {
  await user.click(addTrust());
  const dialog = await proving();
  await user.type(within(dialog).getByLabelText("Current password"), "demo-password-yuki");
  await user.click(within(dialog).getByRole("button", { name: "Confirm" }));
  await closed();
}
