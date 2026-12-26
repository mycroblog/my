// SPDX-License-Identifier: AGPL-3.0-only

// The frame around every screen of a signed-in person: the main navigation, the screen's heading, the button that
// opens the composer, and the menu that holds the places the navigation does not (on a phone, the tab bar's last item).

import type { Locator, Page } from "@playwright/test";
import { Composer } from "./composer";

/** A place the main navigation links to. */
export type Place = "Home" | "Notifications" | "Direct messages" | "Profile" | "Bookmarks" | "Favourites" | "Settings";

/** A place the menu holds. */
export type MenuPlace = "Profile" | "Bookmarks" | "Favourites" | "Lists" | "Settings" | "Announcements" | "Events";

/** The menu open over the screen: the places the navigation does not hold, and what is around the reader. */
export class Menu {
  readonly page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  /** The menu itself, a sheet on a phone and a popover from a tablet's width. */
  get dialog(): Locator {
    return this.page.getByRole("menu", { name: "Menu", exact: true });
  }

  /** The menu's item that leads to `place`. */
  link(place: MenuPlace): Locator {
    return this.dialog.getByRole("menuitem", { name: place, exact: true });
  }

  /** Follows the menu's item to `place`. */
  async goTo(place: MenuPlace): Promise<void> {
    await this.link(place).click();
  }

  /**
   * The menu's item that leads to the place of the reader's rights `place`, at the end of the menu at every width,
   * whose name the words of what waits there follow ("Moderation 3 waiting").
   */
  staff(place: StaffPlace): Locator {
    return this.dialog.getByRole("menuitem", { name: new RegExp(`^${place}(?: \\d+ waiting)?$`) });
  }
}

/** A place of the reader's rights, which the menu holds at its end. */
export type StaffPlace = "Moderation" | "Admin" | "Finance";

export class Frame {
  readonly page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  /** The main navigation; its name is in the reader's language. */
  get navigation(): Locator {
    return this.page.getByRole("navigation", { name: "Main", exact: true });
  }

  /**
   * The main navigation's link to `place`, by its English name, which the words of its count follow while it has one
   * (Notifications, "3 unread").
   */
  link(place: Place): Locator {
    return this.navigation.getByRole("link", { name: new RegExp(`^${place}(?: \\d+ unread)?$`) });
  }

  /** Follows the main navigation's link to `place`. */
  async goTo(place: Place): Promise<void> {
    await this.link(place).click();
  }

  /**
   * The main navigation's button that opens the menu, whose name says the unread direct messages it holds while there
   * are any ("Menu 2 unread in direct messages") and what waits for a moderator inside it.
   */
  get menuButton(): Locator {
    return this.navigation.getByRole("button", { name: /^Menu(?: .+)?$/ });
  }

  /** Opens the menu. */
  async openMenu(): Promise<Menu> {
    await this.menuButton.click();
    return new Menu(this.page);
  }

  /** Follows the menu's item to the place of the reader's rights `place`. */
  async goToStaff(place: StaffPlace): Promise<void> {
    await (await this.openMenu()).staff(place).click();
  }

  /** The heading of the screen, which names it. */
  heading(name: string | RegExp): Locator {
    return this.page.getByRole("main").getByRole("heading", { level: 1, name, exact: true });
  }

  /** The heading of the screen, whatever it names. */
  get anyHeading(): Locator {
    return this.page.getByRole("main").getByRole("heading", { level: 1 });
  }

  /** The main navigation's New post. */
  get newPostButton(): Locator {
    return this.navigation.getByRole("button", { name: "New post", exact: true });
  }

  /** Opens the composer of a new post. */
  async newPost(): Promise<Composer> {
    await this.newPostButton.click();
    return new Composer(this.page.getByRole("dialog", { name: "New post", exact: true }));
  }

  /** Opens the composer of a new post on a phone, where New post floats over the page, outside the navigation. */
  async newPostOnPhone(): Promise<Composer> {
    await this.page.getByRole("button", { name: "New post", exact: true }).click();
    return new Composer(this.page.getByRole("dialog", { name: "New post", exact: true }));
  }

  /**
   * The composer that stands at the head of Home's column for a reader who keeps it there (the settings' Keep the post
   * form on timelines), from a tablet's width: a region, where the other composers are dialogs.
   */
  get composerOnHome(): Composer {
    return new Composer(this.page.getByRole("region", { name: "New post", exact: true }));
  }
}
