// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on Home under an input method (#4214), on the app's screen story: Escape discards what is written,
// but while an input method composes it is the input method's key, which cancels or keeps the composition, and
// nothing is discarded. A composition is the browser's own (CDP Input.imeSetComposition), which no DOM simulation
// runs: the simulations only say that a key marked as composing is left alone.

import { Composer } from "../../../specs/screens";
import { expect, from, test } from "../test";

test("Escape while an input method composes discards nothing in the composer on Home, and Escape after the composition discards with Undo", async ({
  page,
  open,
}) => {
  await open("screens-composer-on-screen--at-rest", { width: from.tablet, height: 800 });
  const composer = new Composer(page.getByRole("region", { name: "New post", exact: true }));
  const undo = page.getByRole("button", { name: "Undo", exact: true });
  await expect(composer.emojiButton).toBeVisible();
  await composer.write("今日は");
  await composer.holds("今日は");

  await composer.compose(["や", "やま", "山"]);
  await composer.holds("今日は山");
  await page.keyboard.press("Escape");

  // What was written before the composition is still there, and nothing says it was discarded.
  await composer.holds(/^今日は/);
  await expect(undo).toHaveCount(0);
  await expect(composer.text).toBeFocused();

  await composer.commit("山");
  await composer.holds("今日は山");
  await page.keyboard.press("Escape");
  await composer.holds("");
  await expect(undo).toBeVisible();
});
