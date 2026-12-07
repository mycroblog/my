// SPDX-License-Identifier: AGPL-3.0-only

// A share link of another site opens the share page for a reader who is signed out: the server's sign-in comes back
// to the whole address, the composer opens filled from the query, and once posted the page offers to close the window
// or go home.

import { SignIn, Share } from "./screens";
import { expect, test } from "./test";

test("a share link sends a signed-out reader through the sign-in to the filled composer, and the post is posted", async ({
  page,
  fresh,
}) => {
  const query = {
    title: "Walking the old canal path",
    text: "Notes from a morning on the towpath.",
    url: "https://blog.test/canal-walk",
  };
  const share = new Share(page);
  await share.open(query);

  const signIn = new SignIn(page);
  await expect(signIn.heading).toBeVisible();
  const reader = await fresh.person();
  await signIn.withPassword(reader.email, reader.password);

  const composer = share.composer();
  await composer.holds(`${query.title}\n${query.text}\n${query.url}`);
  await composer.post();
  await expect(share.heading("Posted")).toBeVisible();
  await expect(share.button("Close window")).toBeVisible();
  await expect(share.button("Go to Home")).toBeVisible();
});
