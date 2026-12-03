// SPDX-License-Identifier: AGPL-3.0-only

// The report panel once sent: Mute asks for how long and mutes for the length chosen; a block of the account, asked
// first, hides Mute, since a block covers it.

import { expect, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import { ReportDialog } from "./report";
import { fakeData, renderFeature } from "./test/feature";
import { muteForTitle, muteLengths } from "./test/mute";

/** Reports sam as spam in a dialog drawn on the scenario, and gives the panel that says the report was sent. */
async function reported() {
  const made = fakeData();
  const account = { id: made.fake.accountId("sam"), username: "sam", acct: "sam", domain: "demo.test" };
  const user = renderFeature(
    made.data,
    <ReportDialog subject={{ kind: "account", account }} onClose={() => undefined} layer={false} />,
  );
  await user.click(await screen.findByRole("radio", { name: /^Spam/ }));
  await user.click(screen.getByRole("button", { name: "Send report" }));
  const sent = within(await screen.findByRole("dialog", { name: "Report sent" }));
  return { ...made, user, sent };
}

// A mute for a time (#3657): Mute, once the report is sent, asks for how long, and mutes for the length chosen.
for (const [length, duration] of [
  ["30 days", 2_592_000],
  ["Until you unmute", 0],
] as const)
  test(`Mute, once the report is sent, asks for how long; "${length}" mutes sam for ${String(duration)} seconds`, async () => {
    const { fake, user, sent } = await reported();
    const muted = fake.script("POST /accounts/{id}/mute");

    await user.click(sent.getByRole("button", { name: /^Mute @sam/ }));

    // The menu is named as its button is; its lengths stand under what it asks.
    const lengths = within(await screen.findByRole("menu", { name: /^Mute @sam/ }));
    expect(lengths.getByRole("group", { name: muteForTitle() })).not.toBeNull();
    expect(lengths.getAllByRole("menuitem").map((item) => item.textContent)).toEqual([...muteLengths]);
    expect(muted.seen).toHaveLength(0);

    await user.click(lengths.getByRole("menuitem", { name: length }));

    const { url, body } = await muted.arrived();
    expect(url.pathname).toEndWith(`/accounts/${fake.accountId("sam")}/mute`);
    expect(body).toEqual({ hide_notifications: true, duration });
  });

test("once the report is sent and the account blocked from it, Mute is no longer offered", async () => {
  const { user, sent } = await reported();
  expect(sent.getByRole("button", { name: /^Mute @sam/ })).not.toBeNull();

  await user.click(sent.getByRole("button", { name: /^Block @sam.*…$/ }));
  const asking = within(await screen.findByRole("alertdialog", { name: /^Block .*@sam.*\?$/ }));
  await user.click(asking.getByRole("button", { name: "Block" }));

  await waitFor(() => {
    expect(sent.getByText(/^You blocked .*@sam.*\.$/)).not.toBeNull();
  });
  expect(sent.queryByRole("button", { name: /^Mute/ })).toBeNull();
});
