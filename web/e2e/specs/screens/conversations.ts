// SPDX-License-Identifier: AGPL-3.0-only

// The direct messages: the list of the reader's conversations, each an article named by its other people ("Hana 花 and
// ليلى Layla") with an Unread mark while unread, its time a link to the conversation, and a More menu that hides it; and
// a conversation's screen, headed Messages: its messages in a feed named "Direct messages with {names}", oldest first,
// the reader's marked "You", then the reply in place, a text box named Message and the button that sends it; and the
// screen of a new message that Send a direct message, over the list, opens.

import { expect, type Locator, type Page } from "@playwright/test";
import { answered } from "./write";

const escaped = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
/** A pattern of display names as a sentence lists them, each isolated from the words around: "A", "A and B", "A, B, and C". */
const listed = (people: readonly string[]) => {
  const each = people.map((name) => `\\u2068?${escaped(name)}\\u2069?`);
  const last = each.pop() ?? "";
  if (each.length === 0) return last;
  return `${each.join(",\\s+")},?\\s+and\\s+${last}`;
};

/**
 * Settles once the server has answered the client's read of a conversation; ask before what makes the client mark it
 * read (opening it, a post arriving in it), and await it before reloading: the screen shows it read before the answer.
 */
export function conversationRead(page: Page): Promise<void> {
  const read = page.waitForResponse(
    (r) => r.request().method() === "POST" && /\/conversations\/[^/]+\/read$/.test(new URL(r.url()).pathname),
  );
  return read.then(() => undefined);
}

export class Conversations {
  readonly page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  /** The screen's heading. */
  get heading(): Locator {
    return this.page.getByRole("main").getByRole("heading", { level: 1, name: "Direct messages", exact: true });
  }

  /** The reader's conversations, the one with the newest post first. */
  get feed(): Locator {
    return this.page.getByRole("feed", { name: "Direct messages", exact: true });
  }

  /** The conversation with `names`, the other people's display names as the list says them ("A and B"). */
  conversation(names: string): Locator {
    return this.feed.getByRole("article", { name: names, exact: true });
  }

  /** The mark of the conversation with `names` while it is unread. */
  unread(names: string): Locator {
    return this.conversation(names).getByRole("img", { name: "Unread", exact: true });
  }

  /** Send a direct message, the entry over the list: its name, then the line that says who sees what is sent. */
  get newMessageEntry(): Locator {
    return this.page.getByRole("main").getByRole("link", {
      name: /^Send a direct message\s*Only the people you pick can see it\.$/,
    });
  }

  /** Opens the screen of a new message from Send a direct message. */
  async newMessage(): Promise<NewMessage> {
    await this.newMessageEntry.click();
    return new NewMessage(this.page);
  }

  /** Opens the conversation with `names` from its time, the link to it. */
  async open(names: string): Promise<Conversation> {
    await this.conversation(names).getByRole("time").click();
    return new Conversation(this.page, names);
  }

  /** Hides the conversation with `names` from its More menu, and returns once the server has answered. */
  async hide(names: string): Promise<void> {
    await answered(this.page, { methods: ["POST"], path: /\/conversations\/[^/]+\/hide$/ }, async () => {
      await this.conversation(names).getByRole("button", { name: "More", exact: true }).click();
      await this.page.getByRole("menuitem", { name: "Hide from the list", exact: true }).click();
    });
  }

  /** The line that says the conversation with `names` (isolated from the words around) was hidden and comes back. */
  hidden(names: string): Locator {
    return this.page
      .getByRole("main")
      .getByText(
        new RegExp(
          `^You hid your direct messages with \\u2068?${escaped(names)}\\u2069? from the list\\. They come back when a new message arrives\\.$`,
        ),
      );
  }
}

/**
 * The screen of a new message, headed Send a direct message under a back button to the list: the To field, where the
 * reader finds people by name or handle and adds one by pressing their row of what the search found ("Add {name}
 * ({handle})"), each then a chip with ×; and the message's form, named Send a direct message while nobody is picked and
 * "Your message to {names}" after, its audience Direct, its text box Message and Send.
 */
export class NewMessage {
  readonly page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  /** The screen's heading. */
  get heading(): Locator {
    return this.page.getByRole("main").getByRole("heading", { level: 1, name: "Send a direct message", exact: true });
  }

  /** The field of whom the message goes to. */
  get to(): Locator {
    return this.page.getByRole("main").getByRole("searchbox", { name: "To", exact: true });
  }

  /** What the search found, each a row that adds the person, or says Added once picked. */
  get found(): Locator {
    return this.page.getByRole("main").getByRole("group", { name: "People found", exact: true });
  }

  /** The row of what the search found that adds `name`, of the whole handle `@username@domain`. */
  row(username: string, name: string): Locator {
    return this.found.getByRole("button", {
      name: new RegExp(`^Add \\u2068?${escaped(name)}\\u2069?, \\u2068?@${escaped(username)}@[^\\s\\u2069]+\\u2069?$`),
    });
  }

  /** The × of the chip of `name`, a person picked. */
  remove(name: string): Locator {
    return this.page.getByRole("main").getByRole("button", { name: `Remove ${name}`, exact: true });
  }

  /**
   * The message's form, named for `people` (display names, in the order picked, each isolated from the words around and
   * joined as "A and B"), or Send a direct message while nobody is picked.
   */
  form(people: readonly string[] = []): Locator {
    const name = people.length === 0 ? /^Send a direct message$/ : new RegExp(`^Your message to ${listed(people)}$`);
    return this.page.getByRole("main").getByRole("form", { name });
  }

  /** The line of the form that says who sees the message. */
  audience(people: readonly string[] = []): Locator {
    return this.form(people).getByText("Direct", { exact: true });
  }

  /** Send, named for `people` once someone is picked, plain Send while nobody is. */
  send(people: readonly string[] = []): Locator {
    const name = people.length === 0 ? /^Send$/ : new RegExp(`^Send to ${listed(people)}$`);
    return this.form(people).getByRole("button", { name });
  }

  /**
   * Finds the person of `username` by their whole username, adds them by pressing their row, and returns once their chip
   * shows `name`, the To field is empty again and what the search found has closed.
   */
  async pick(username: string, name: string): Promise<void> {
    await this.to.fill(username);
    await this.row(username, name).click();
    await expect(this.remove(name)).toBeVisible();
    await expect(this.to).toHaveValue("");
    await expect(this.to).toBeFocused();
    await expect(this.found).toHaveCount(0);
  }

  /** Writes `text` to `people`, the display names picked in their order, sends it, and returns once it was posted. */
  async write(people: readonly string[], text: string): Promise<void> {
    await this.form(people).getByRole("textbox", { name: "Message", exact: true }).fill(text);
    await answered(this.page, { methods: ["POST"], path: /\/statuses$/ }, async () => {
      await this.send(people).click();
    });
  }
}

export class Conversation {
  readonly page: Page;
  /** The other people's display names, as the screen says them. */
  readonly names: string;

  constructor(page: Page, names: string) {
    this.page = page;
    this.names = names;
  }

  /** The screen's heading. */
  get heading(): Locator {
    return this.page.getByRole("main").getByRole("heading", { level: 1, name: "Messages", exact: true });
  }

  /** The conversation's messages, oldest first; the names in its name are isolated from the words around them. */
  get feed(): Locator {
    return this.page.getByRole("feed", {
      name: new RegExp(`^Direct messages with \\u2068?${escaped(this.names)}\\u2069?$`),
    });
  }

  /** The posts of the conversation, oldest first. */
  get posts(): Locator {
    return this.feed.getByRole("article");
  }

  /** The post of `author` (a display name) that holds `text`. */
  post(author: string, text: string): Locator {
    return this.feed.getByRole("article", { name: author, exact: true }).filter({ hasText: text });
  }

  /** The reply in place, a form named for the people it goes to ("Your message to {names}"). */
  get replyForm(): Locator {
    return this.page
      .getByRole("main")
      .getByRole("form", { name: new RegExp(`^Your message to \\u2068?${escaped(this.names)}\\u2069?$`) });
  }

  /** The text box of the reply in place. */
  get replyBox(): Locator {
    return this.replyForm.getByRole("textbox", { name: "Message", exact: true });
  }

  /** The button that sends the reply in place ("Send to {names}"). */
  get replyButton(): Locator {
    return this.replyForm.getByRole("button", {
      name: new RegExp(`^Send to \\u2068?${escaped(this.names)}\\u2069?$`),
    });
  }

  /** Writes `text` in the reply in place and sends it, and returns once the server has answered. */
  async reply(text: string): Promise<void> {
    await this.replyBox.fill(text);
    await answered(this.page, { methods: ["POST"], path: /\/statuses$/ }, async () => {
      await this.replyButton.click();
    });
  }

  /** Goes back to the list of the direct messages. */
  async back(): Promise<Conversations> {
    await this.page.getByRole("main").getByRole("button", { name: "Direct messages", exact: true }).click();
    return new Conversations(this.page);
  }
}
