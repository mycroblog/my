// SPDX-License-Identifier: AGPL-3.0-only

// The editor of the navigation's order (ADR-0110 §11): the places and the divider "From here, in the menu" as one
// list, which the reader orders by hand. The places before the divider are the bar's (the rail or the sidebar, and on a
// phone the first five of them as tabs); the ones after it are in the Menu. The same editor orders the reader's own
// navigation and, for an administrator, the server's default.
//
// A row is a place's glyph and name between the handle it is dragged by, at its start, and its Move up and Move down
// buttons, at its end; the divider is a row too, moved the same ways, a rule with its words. A caption over the list
// says its first part is the bar's. A place before the divider that a phone's five tabs cannot hold says so (`phone`).
// Every row is moved by the pointer (its handle, or the row itself), by the keyboard and by assistive technology
// (React Aria's GridList and its drag and drop, which hold the drag's own words in the reader's language), and by its
// buttons. After a move, the row's new position and where the place now is are read (a polite live region), and the
// focus stays on the button pressed, in its new place, or on the other one where the row reached an end of the list.
//
// The order saves at once (ADR-0110 §1): `onChange` gives the new one as it is made, and the editor takes its save
// state (`save`, a `SaveState`), which stands in the place of the line about it (`about`), as a setting's does. Nothing
// here takes a hue: the bar's part and the menu's are told by the divider and by words, which forced colors keep.

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { DropIndicator, GridList, GridListItem, useDragAndDrop, type Key } from "react-aria-components";
import { tv } from "tailwind-variants/lite";
import { ButtonBase } from "./button";
import { IconButton } from "./icon-button";
import { Icon, type IconName } from "./icons";
import { Box, Layers, Row, Spoken, Stack } from "./layout";
import { stringsIn, useReader } from "./locale";
import { SaveControlContext } from "./save-state";

/** The id of the divider in an order: the places after it are in the Menu. */
export const navOrderDivider = "divider";

/** How many places a phone's tab bar holds before its Menu (ADR-0110 §11). */
const phoneTabs = 5;

/** A place of the navigation, as the editor shows it. */
export type NavOrderPlace = {
  /** Its id in the order. */
  readonly id: string;
  readonly icon: IconName;
  /** Its name, as the navigation's item names it. */
  readonly label: string;
};

/**
 * How the editor shows the places a phone's tab bar cannot hold: a caption under each (`caption`), one line where the
 * phone's Menu starts (`cut`), or a picture of the phone's tab bar over the list (`preview`). Open among options.
 */
export type NavOrderPhone = "caption" | "cut" | "preview";

export type NavOrderProps = {
  /** What the list orders, its name for assistive technology (Order of the navigation). */
  label: string;
  /** What the reader may do with it, the line over the list, in whose place the save state stands. */
  about: string;
  /** The places it orders, by id: the ones the server offers. */
  places: readonly NavOrderPlace[];
  /** The order: the ids of the places and `navOrderDivider`, the bar's first. An id of no place is left out. */
  order: readonly string[];
  /** The new order, as the reader makes it: the ids of the places and `navOrderDivider`. */
  onChange: (order: string[]) => void;
  /** Its save state (a `SaveState`), in the line about it while there is one; `null` while it has nothing to say. */
  save: ReactNode | null;
  phone?: NavOrderPhone | undefined;
};

const look = tv({
  slots: {
    about: "text-caption text-muted-text [word-break:auto-phrase]",
    covered: "invisible",
    caption: "text-caption text-muted-text [word-break:auto-phrase]",
    list: "outline-hidden",
    // A row is a finger's target tall; its focus is the ring a keyboard's focus shows, and while it is dragged it
    // dims in its place.
    row: [
      "box-border min-h-icon-button-touch rounded-control outline-hidden",
      "data-focus-visible:shadow-focus data-dragging:opacity-disabled",
    ],
    name: "text-body text-text [word-break:auto-phrase]",
    // The divider: its words in the label's weight, muted, and a rule of the muted text's color across the room left,
    // which keeps 3:1 on the raised surface and shows in forced colors.
    divider: "text-caption font-label text-muted-text [word-break:auto-phrase]",
    rule: "h-px bg-muted-text forced-colors:bg-[CanvasText]",
    // Where the phone's Menu starts among the bar's places: a dashed rule, apart from the divider's solid one.
    cut: "border-0 border-t border-dashed border-muted-text",
    // Where a dragged row goes: a line of the text's color between two rows.
    drop: "h-0 outline-hidden data-drop-target:outline-2 data-drop-target:outline-text data-drop-target:outline-solid",
    // A picture of a phone's tab bar: its cells on the page's surface, the glyphs in the text's color.
    bar: "box-border h-control-form rounded-control bg-surface text-text",
  },
});

/** Where a row of the order stands: in the bar, in the bar but in the Menu on a phone, or in the Menu. */
type Standing = "bar" | "phoneMenu" | "menu";

/** Where each id of the order stands, by its place among the bar's. */
function standings(order: readonly string[]): Map<string, Standing> {
  const out = new Map<string, Standing>();
  let before = true;
  let n = 0;
  for (const id of order) {
    if (id === navOrderDivider) {
      before = false;
      continue;
    }
    out.set(id, !before ? "menu" : n < phoneTabs ? "bar" : "phoneMenu");
    if (before) n += 1;
  }
  return out;
}

/** The order with the ids `moving` put before or after `target`. */
function reordered(order: readonly string[], moving: readonly string[], target: string, after: boolean): string[] {
  const rest = order.filter((id) => !moving.includes(id));
  const at = rest.indexOf(target) + (after ? 1 : 0);
  return [...rest.slice(0, at), ...moving, ...rest.slice(at)];
}

/** What is read after a move. */
type Said = { readonly text: string; readonly n: number };

/** The editor of the navigation's order: the places and the divider as one list, ordered by hand. */
export function NavOrder({ label, about, places, order, onChange, save, phone = "caption" }: NavOrderProps) {
  const s = look();
  const { lang } = useReader(undefined);
  const { t } = stringsIn(lang);
  const byId = new Map(places.map((p) => [p.id, p]));
  const shown = order.filter((id) => id === navOrderDivider || byId.has(id));
  const standing = standings(shown);
  const list = useRef<HTMLDivElement>(null);
  // The button to put the focus on once the row it moved stands in its new place.
  const focusing = useRef<{ id: string; which: "up" | "down" } | null>(null);
  const [said, setSaid] = useState<Said | null>(null);
  const saying = save !== null && save !== undefined && save !== false;

  const nameOf = (id: string) => (id === navOrderDivider ? t("nav_order.divider") : (byId.get(id)?.label ?? id));

  const move = (next: string[], id: string) => {
    const at = standings(next).get(id);
    const values = { name: nameOf(id), position: next.indexOf(id) + 1, count: next.length };
    const text =
      at === undefined
        ? t("nav_order.moved", values)
        : t(
            at === "bar"
              ? "nav_order.moved_bar"
              : at === "menu"
                ? "nav_order.moved_menu"
                : "nav_order.moved_phone_menu",
            values,
          );
    setSaid((was) => ({ text, n: (was?.n ?? 0) + 1 }));
    onChange(next);
  };

  const step = (id: string, up: boolean) => {
    const now = shown;
    const i = now.indexOf(id);
    const j = up ? i - 1 : i + 1;
    if (i < 0 || j < 0 || j >= now.length) return;
    const next = [...now];
    next[i] = now[j] ?? id;
    next[j] = id;
    // A row that reaches an end of the list disables the button that took it there: the focus goes to its other
    // button first, before the button it is on is disabled under it, which would drop it to the list.
    const end = j === 0 || j === now.length - 1;
    const button = (row: string, which: string) =>
      list.current?.querySelector<HTMLElement>(`[data-nav-order="${CSS.escape(row)}"] [data-move="${which}"]`);
    const stays = end ? !up : up;
    if (end) button(id, stays ? "up" : "down")?.focus();
    focusing.current = { id, which: stays ? "up" : "down" };
    move(next, id);
  };

  // The row moved in the document: the focus goes back to its button, which it may have left as the row moved.
  useLayoutEffect(() => {
    const want = focusing.current;
    if (want === null) return;
    focusing.current = null;
    const target = list.current?.querySelector<HTMLElement>(
      `[data-nav-order="${CSS.escape(want.id)}"] [data-move="${want.which}"]`,
    );
    if (target !== null && target !== undefined && target !== document.activeElement) target.focus();
  });

  const { dragAndDropHooks } = useDragAndDrop({
    getItems: (keys: Set<Key>) => [...keys].map((key) => ({ "text/plain": nameOf(String(key)) })),
    onReorder: (e) => {
      const moving = [...e.keys].map(String);
      const first = moving[0];
      if (first === undefined) return;
      move(reordered(shown, moving, String(e.target.key), e.target.dropPosition === "after"), first);
    },
    renderDropIndicator: (target) => <DropIndicator target={target} className={s.drop()} />,
  });

  const firstPhoneMenu = shown.find((id) => standing.get(id) === "phoneMenu");
  const tabs = shown.filter((id) => standing.get(id) === "bar");

  const controls = (id: string, i: number) => (
    <Row as="span" inline rigid align="center">
      <IconButton
        icon="moveUp"
        label={t("nav_order.up")}
        tip
        isDisabled={i === 0}
        data-move="up"
        onPress={() => {
          step(id, true);
        }}
      />
      <IconButton
        icon="moveDown"
        label={t("nav_order.down")}
        tip
        isDisabled={i === shown.length - 1}
        data-move="down"
        onPress={() => {
          step(id, false);
        }}
      />
    </Row>
  );

  const handle = (
    <ButtonBase kind="icon" size="icon" slot="drag">
      <Icon name="drag" place="action" />
    </ButtonBase>
  );

  const phoneLine = (
    <Row as="span" align="center" gap="entry-caption" className={s.caption()}>
      <Icon name="menu" place="caption" />
      <span>{t("nav_order.phone_menu")}</span>
    </Row>
  );

  return (
    <Stack gap="screen-air">
      <Layers>
        <p className={saying ? `${s.about()} ${s.covered()}` : s.about()}>{about}</p>
        <span role="status">
          <SaveControlContext value={() => list.current?.focus()}>{saying && save}</SaveControlContext>
        </span>
      </Layers>
      {phone === "preview" && (
        <Stack gap="hair" aria-hidden="true">
          <span className={s.caption()}>{t("nav_order.on_phone")}</span>
          <Row even align="center" className={s.bar()}>
            {tabs.map((id) => {
              const place = byId.get(id);
              return (
                place !== undefined && (
                  <Row key={id} as="span" align="center" justify="center">
                    <Icon name={place.icon} place="navigation" />
                  </Row>
                )
              );
            })}
            <Row as="span" align="center" justify="center">
              <Icon name="menu" place="navigation" />
            </Row>
          </Row>
        </Stack>
      )}
      <Stack gap="hair">
        <span className={s.caption()}>{t("nav_order.bar")}</span>
        <GridList ref={list} aria-label={label} layout="stack" dragAndDropHooks={dragAndDropHooks} className={s.list()}>
          {shown.map((id, i) => {
            if (id === navOrderDivider)
              return (
                <GridListItem
                  key={id}
                  id={id}
                  textValue={t("nav_order.divider")}
                  className={s.row()}
                  data-nav-order={id}
                >
                  <Row align="center" gap="menu-icon-gap">
                    {handle}
                    <span className={s.divider()}>{t("nav_order.divider")}</span>
                    <Box grow aria-hidden="true" className={s.rule()} />
                    {controls(id, i)}
                  </Row>
                </GridListItem>
              );
            const place = byId.get(id);
            if (place === undefined) return null;
            const overflow = standing.get(id) === "phoneMenu";
            return (
              <GridListItem key={id} id={id} textValue={place.label} className={s.row()} data-nav-order={id}>
                <Stack gap="hair">
                  {phone === "cut" && id === firstPhoneMenu && (
                    <Row align="center" gap="entry-caption" aria-hidden="true">
                      {phoneLine}
                      <Box grow className={s.cut()} />
                    </Row>
                  )}
                  <Row align="center" gap="menu-icon-gap">
                    {handle}
                    <Icon name={place.icon} place="action" />
                    <Stack grow gap="hair">
                      <span className={s.name()}>{place.label}</span>
                      {overflow && (phone === "caption" ? phoneLine : <Spoken>{t("nav_order.phone_menu")}</Spoken>)}
                    </Stack>
                    {controls(id, i)}
                  </Row>
                </Stack>
              </GridListItem>
            );
          })}
        </GridList>
      </Stack>
      <span role="status">{said !== null && <Spoken key={said.n}>{said.text}</Spoken>}</span>
    </Stack>
  );
}
