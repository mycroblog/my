// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on Home under an input method (#4214), on the app's screen story: Escape discards what is written,
// but while an input method composes it is the input method's key, which cancels or keeps the composition, and
// nothing is discarded. A composition is the browser's own (CDP Input.imeSetComposition), which no DOM simulation
// runs: the simulations only say that a key marked as composing is left alone. And its suggestions, which nothing of it
// cuts though what is written scrolls inside it (#4254).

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

for (const { lines, name } of [
  { lines: 0, name: "at rest" },
  { lines: 40, name: "taller than the viewport" },
])
  test(`the suggestions show whole in the composer on Home ${name}, and follow the caret's line`, async ({
    page,
    open,
  }) => {
    await open("screens-composer-on-screen--at-rest", { width: from.tablet, height: 800 });
    const composer = new Composer(page.getByRole("region", { name: "New post", exact: true }));
    await expect(composer.emojiButton).toBeVisible();
    await composer.write(`${"line\n".repeat(lines)}#`);
    // The input method's word opens them as typing does.
    await composer.compose(["写"]);
    const list = composer.suggestions("Hashtags");
    await expect(list).toBeVisible();

    /** Whether each corner of the list is painted, over all else, and how far the list is from the text's last line. */
    const seen = () =>
      list.evaluate((el) => {
        const { top, bottom, left, right } = el.getBoundingClientRect();
        const inset = 12;
        const whole = [top + inset, bottom - inset].every((y) =>
          [left + inset, right - inset].every((x) => el.contains(document.elementFromPoint(x, y))),
        );
        const text = el.closest("section")?.querySelector("[role=textbox]")?.getBoundingClientRect();
        if (text === undefined) throw new Error("the list is not in the composer");
        return { whole, from: Math.round(top - text.bottom) };
      });
    await expect.poll(async () => (await seen()).whole).toBe(true);
    const { from: before } = await seen();

    await page.evaluate(() => {
      window.scrollBy(0, 60);
    });
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
    await expect.poll(seen).toEqual({ whole: true, from: before });
  });

for (const locale of ["en", "ar-XB"] as const)
  test(`the suggestions of the composer on Home stand across its text's box in ${locale}`, async ({ page, open }) => {
    await open("screens-composer-on-screen--at-rest", { width: from.tablet, height: 800, locale });
    const text = page.getByRole("main").getByRole("textbox");
    await text.click();
    await page.keyboard.type(":sm");
    const list = page.getByRole("listbox");
    await expect(list).toBeVisible();
    const off = () =>
      list.evaluate((el) => {
        const box = el.closest("section")?.querySelector("[role=textbox]")?.parentElement?.getBoundingClientRect();
        if (box === undefined) throw new Error("the list is not in the composer");
        const { left, right } = el.getBoundingClientRect();
        return [Math.round(left - box.left), Math.round(right - box.right)];
      });
    await expect.poll(off).toEqual([0, 0]);
  });
