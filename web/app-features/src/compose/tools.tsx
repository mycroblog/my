// SPDX-License-Identifier: AGPL-3.0-only

// The tools of a row that sends what is written, which the post composer and the article editor share: the form that
// sets the time it goes out within the server's limits (ADR-0156 §7), in the reader's zone, and the language it is
// written in, by the language's name in its own words.

import { languageName, localInput, localInstant, readerZone, ScheduleForm } from "@my/app-components";
import { FormPopup, MenuGroup, MenuItem, MenuSurface, ToolText, useTimeZone, wallTime } from "@my/design-system";
import { useState, type ReactElement } from "react";
import type { stringsIn } from "../locale";

type T = ReturnType<typeof stringsIn>["t"];

/** How near and how far ahead a post may be scheduled. */
type ScheduleLimits = { readonly minLeadMinutes: number; readonly maxLeadDays: number };

/**
 * A time `minutes` from now, at the next whole hour of the reader's zone after it: where the schedule's field starts.
 */
function nextHour(timeZone: string | undefined, minutes = 60): Date {
  const after = Math.floor((Date.now() + minutes * 60_000) / 60_000) * 60_000;
  return new Date(after + (60 - wallTime(new Date(after), timeZone).minute) * 60_000);
}

/**
 * What is wrong with a time to post at (the field's value, a time of the reader's zone), by the server's limits;
 * undefined when it is within them.
 */
function scheduleProblem(
  value: string,
  limits: ScheduleLimits,
  t: T,
  timeZone: string | undefined,
): string | undefined {
  const at = localInstant(value, timeZone);
  if (value === "" || Number.isNaN(at.getTime())) return t("compose.schedule.invalid");
  if (at.getTime() < Date.now() + limits.minLeadMinutes * 60_000)
    return t("compose.schedule.too_soon", { minutes: limits.minLeadMinutes });
  if (at.getTime() > Date.now() + limits.maxLeadDays * 86_400_000)
    return t("compose.schedule.too_far", { days: limits.maxLeadDays });
  return undefined;
}

type ScheduleProps = {
  /** When it goes out (ISO 8601), none while it goes out at once. */
  at: string | undefined;
  limits: ScheduleLimits;
  onSet: (at: string | undefined) => void;
  t: T;
  locale: string;
};

/**
 * The form that sets the time it goes out, from `at` (the next whole hour while none is set), within the server's
 * limits, in the reader's zone: Set gives `onSet` the time, and Clear, while one is set, none; either is `onDone`.
 */
export function ScheduleTimeForm({ at, limits, onSet, t, locale, onDone }: ScheduleProps & { onDone: () => void }) {
  const timeZone = useTimeZone();
  const [value, setValue] = useState(() => localInput(at === undefined ? nextHour(timeZone) : new Date(at), timeZone));
  const error = scheduleProblem(value, limits, t, timeZone);
  return (
    <ScheduleForm
      title={t("compose.schedule")}
      label={t("compose.schedule.field")}
      value={value}
      onChange={setValue}
      min={new Date(Date.now() + limits.minLeadMinutes * 60_000)}
      max={new Date(Date.now() + limits.maxLeadDays * 86_400_000)}
      zone={readerZone(locale, new Date(), timeZone)}
      hint={t("compose.schedule.limits", { minutes: limits.minLeadMinutes, days: limits.maxLeadDays })}
      error={error}
      confirm={{
        label: t("compose.schedule.set"),
        onPress: () => {
          if (error !== undefined) return;
          onSet(localInstant(value, timeZone).toISOString());
          onDone();
        },
      }}
      clear={
        at === undefined
          ? undefined
          : {
              label: t("compose.schedule.clear"),
              onPress: () => {
                onSet(undefined);
                onDone();
              },
            }
      }
    />
  );
}

/**
 * The schedule's form (`ScheduleTimeForm`), opened by its trigger (a pressable, which opens and closes it) on the one
 * menu's surface, and closed by Set or Clear.
 */
export function Schedule({
  open,
  setOpen,
  trigger,
  ...form
}: ScheduleProps & { open: boolean; setOpen: (o: boolean) => void; trigger: ReactElement }) {
  return (
    <FormPopup open={open} onOpenChange={setOpen} label={form.t("compose.schedule")} trigger={trigger}>
      <ScheduleTimeForm
        {...form}
        onDone={() => {
          setOpen(false);
        }}
      />
    </FormPopup>
  );
}

/** The languages offered: the post's, the reader's default and the app's, each once. */
const appLanguages = ["en", "ja", "de", "es", "fr", "pt-BR", "zh-CN", "zh-TW"];

/** A language by its name in its own words (English, 日本語), its first letter capitalized as a picker lists it. */
function ownName(tag: string): string {
  const name = languageName(tag, tag) ?? tag;
  return name.charAt(0).toLocaleUpperCase(tag) + name.slice(1);
}

/**
 * The language tool, by the language's name, and its menu: the language chosen (`current`, empty for none), the
 * reader's default (`preferred`, or the app's, `lang`, while it is none), marked so, then the app's languages; with
 * `settings`, a link at its foot to the setting of the default, which `onFollow` hears as it is followed.
 */
export function Language({
  current,
  preferred,
  lang,
  onChoose,
  t,
  open,
  setOpen,
  settings,
}: {
  current: string;
  preferred: string;
  lang: string;
  onChoose: (language: string) => void;
  t: T;
  open: boolean;
  setOpen: (o: boolean) => void;
  settings?: { href: string; onFollow: () => void } | undefined;
}) {
  const tags = [current, preferred, lang, ...appLanguages].filter(
    (tag, i, all) => tag !== "" && tag !== "und" && all.indexOf(tag) === i,
  );
  const shown = current === "" ? lang : current;
  const preset = preferred === "" || preferred === "und" ? lang : preferred;
  return (
    <MenuSurface
      open={open}
      onOpenChange={setOpen}
      label={t("compose.language")}
      placement="bottom end"
      trigger={
        <ToolText
          label={t("compose.language.tool", { language: ownName(shown) })}
          lang={shown}
          short={shown.split("-")[0]?.toUpperCase()}
        >
          {ownName(shown)}
        </ToolText>
      }
    >
      <LanguageItems tags={tags} shown={shown} preset={preset} onChoose={onChoose} t={t} settings={settings} />
    </MenuSurface>
  );
}

/**
 * The language menu's items, each by its own name, the default (`preset`) marked so, and the link to its setting:
 * drawn, and named, only while the menu is.
 */
function LanguageItems({
  tags,
  shown,
  preset,
  onChoose,
  t,
  settings,
}: {
  tags: readonly string[];
  shown: string;
  preset: string;
  onChoose: (language: string) => void;
  t: T;
  settings: { href: string; onFollow: () => void } | undefined;
}) {
  return (
    <>
      <MenuGroup chosen={shown} onChoose={onChoose}>
        {tags.map((tag) => (
          <MenuItem
            key={tag}
            id={tag}
            icon="translate"
            about={tag === preset ? t("compose.language.default") : undefined}
          >
            {ownName(tag)}
          </MenuItem>
        ))}
      </MenuGroup>
      {settings && (
        <MenuGroup>
          <MenuItem id="settings" icon="settings" href={settings.href} onAction={settings.onFollow}>
            {t("compose.language.settings")}
          </MenuItem>
        </MenuGroup>
      )}
    </>
  );
}
