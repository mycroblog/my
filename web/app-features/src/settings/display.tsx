// SPDX-License-Identifier: AGPL-3.0-only

// Display and posting, the entry of the settings at /settings/display (FR-007, FR-110, FR-114, FR-208): the language
// and the time zone the app shows, each the account's choice or the browser's; the colour scheme, light, dark or the
// device's, how much the app moves, the device's, reduced or in full, and how large a post's pictures are drawn, large
// or small, each kept on this device alone (@my/platform's theme.ts, motion.ts and picture-size.ts); how large a link's
// preview is; whether the post composer stays on Home from a tablet's width, kept on this device alone too
// (@my/platform's composer-on-screen.ts); the door to the order of the navigation (navigation.tsx);
// what a new post starts with (who can see it, its language, whether media needs a description, and who can reply
// to, boost and quote it, each with the choices the composer offers for one post); and what the timelines show (the languages, none chosen meaning all, and new posts as they arrive). Where the server itself
// requires a description of media, the switch of it stands on and cannot be changed. Every control saves at
// once and says so in the line under its name (controls.tsx, saving.tsx): the change shows at once, as the account's preferences show
// it everywhere (app-data), and goes back to what the server has when the server does not take it. The language
// changes the whole app without a reload (the app's reader).

import {
  choiceOf,
  ruleOf,
  useInstance,
  usePreferences,
  usePreferencesRead,
  useUpdatePreferences,
  type Interaction,
  type InteractionChoice,
  type LinkCardSize,
  type Preferences,
  type PreferencesChange,
  type Visibility,
} from "@my/app-data";
import {
  Button,
  Select,
  SettingRow,
  SettingsList,
  SettingsListRow,
  SettingsScreen,
  SettingsSection,
  useLocale,
  type SelectOption,
} from "@my/design-system";
import {
  keepComposerOnScreen,
  keepMotionChoice,
  keepPictureSizeChoice,
  keepThemeChoice,
  readComposerOnScreen,
  readMotionChoice,
  readPictureSizeChoice,
  readThemeChoice,
  watchComposerOnScreen,
  watchMotionChoice,
  watchPictureSizeChoice,
  watchThemeChoice,
  type MotionChoice,
  type PictureSizeChoice,
  type ThemeChoice,
} from "@my/platform";
import { useId, useSyncExternalStore } from "react";
import { asksApproval, choiceText, interactionChoices, interactions } from "../interactions";
import { stringsIn } from "../locale";
import type { MessageId } from "../messages.gen";
import { Choice, Toggle } from "./controls";
import type { SettingsEntryProps } from "./entries";
import { languageOptions, ownName, withLanguage } from "./languages";
import { ReadingNotice } from "./parts";
import { useSaving } from "./saving";
import { timeZoneOptions, withTimeZone } from "../time-zones";

type T = ReturnType<typeof stringsIn>["t"];

/** The address of the entry's page, which a change that could not be said in place leads back to. */
const page = "/settings/display";

/** The value of the option that follows the browser, and of the post language that follows the display language. */
const browser = "";
const undetermined = "und";

/** The app's languages as options, each by its own name. */
const displayLanguages = (languages: readonly string[]): readonly SelectOption[] =>
  languages.map((value) => ({ value, label: ownName(value) }));

/**
 * The option of the display language the account chose: the language itself, else the app's language it is shown in
 * (ja for ja-JP), else itself, which the app has no words for and shows as the browser's.
 */
function chosenLanguage(locale: string, languages: readonly string[]): string {
  if (languages.includes(locale)) return locale;
  let language: string | undefined;
  try {
    ({ language } = new Intl.Locale(locale));
  } catch {
    return locale;
  }
  return languages.includes(language) ? language : locale;
}

/** The visibilities a new post may start with, from the widest; a one-person server has no local posts (ADR-0152). */
function visibilityOptions(current: Visibility, single: boolean, t: T): readonly SelectOption[] {
  const offered: Visibility[] = single ? ["public", "unlisted", "private"] : ["public", "local", "unlisted", "private"];
  // A default set elsewhere (direct) stays shown until the reader chooses another.
  return [...offered, ...(offered.includes(current) ? [] : [current])].map((value) => ({
    value,
    label: t(`compose.visibility.${value}`),
  }));
}

/** The name of the choice of who may do each kind of interaction with a new post, in the composer's words. */
const interactionLabel = {
  reply: "settings.display.reply",
  announce: "settings.display.boost",
  quote: "settings.display.quote",
} as const satisfies Record<Interaction, MessageId>;

/** A choice of who may interact as the value of an option: its audience, and whether others may ask for approval. */
const choiceValue = (choice: InteractionChoice): string =>
  asksApproval(choice) ? `${choice.audience}+approval` : choice.audience;

/**
 * Who may reply to, boost and quote a new post by default: a choice a kind, each with every choice the composer
 * offers for one post, in the composer's words (../interactions.ts): an audience at once, alone or with everyone else
 * by the author's approval. A default set elsewhere reads as the composer reads it (any approval is everyone else's).
 */
function InteractionDefaults({
  policy,
  onChange,
  t,
}: {
  policy: Preferences["default_interaction_policy"];
  /** Saves the default of one kind. */
  onChange: (kind: Interaction, choice: InteractionChoice) => Promise<unknown>;
  t: T;
}) {
  const options = interactionChoices.map((choice) => ({ value: choiceValue(choice), label: choiceText(choice, t) }));
  return interactions.map((kind) => (
    <Choice
      page={page}
      key={kind}
      label={t(interactionLabel[kind])}
      options={options}
      value={choiceValue(choiceOf(policy[kind]))}
      onChoose={(value) => {
        const chosen = interactionChoices.find((choice) => choiceValue(choice) === value);
        return chosen === undefined ? Promise.resolve() : onChange(kind, chosen);
      }}
    />
  ));
}

/**
 * The languages the timelines show: the choice that adds one, and close under it, as the setting's own, the ones
 * chosen, each with Remove.
 */
function TimelineLanguages({
  chosen,
  onChange,
  lang,
  t,
}: {
  chosen: readonly string[];
  /** Saves the languages to show. */
  onChange: (languages: string[]) => Promise<unknown>;
  lang: string;
  t: T;
}) {
  const id = useId();
  const name = t("settings.display.timeline_languages");
  const { state, save } = useSaving(name, page);
  // The choice holds no language: what it says is that all show, or that one more can be added.
  const first = t(
    chosen.length === 0 ? "settings.display.timeline_languages.all" : "settings.display.timeline_languages.add",
  );
  return (
    <SettingRow
      id={id}
      label={name}
      about={t("settings.display.timeline_languages.about")}
      save={state}
      values={
        chosen.length > 0 && (
          <SettingsList label={name}>
            {chosen.map((tag) => (
              <SettingsListRow
                key={tag}
                title={ownName(tag)}
                end={
                  <Button
                    size="timeline"
                    aria-label={t("settings.display.timeline_languages.remove.name", { language: ownName(tag) })}
                    onPress={() => {
                      save(() => onChange(chosen.filter((other) => other !== tag)));
                    }}
                  >
                    {t("settings.display.timeline_languages.remove")}
                  </Button>
                }
              />
            ))}
          </SettingsList>
        )
      }
    >
      <Select
        options={[{ value: "", label: first }, ...languageOptions(lang).filter((o) => !chosen.includes(o.value))]}
        value=""
        onChange={(tag) => {
          if (tag !== "") save(() => onChange([...chosen, tag]));
        }}
      />
    </SettingRow>
  );
}

/** The device's choice of the app's colour scheme, kept on this device and shown at once (@my/platform's theme.ts). */
function Theme({ t }: { t: T }) {
  const choice = useSyncExternalStore(watchThemeChoice, readThemeChoice, () => "system" as const);
  const options: readonly { value: ThemeChoice; label: string }[] = [
    { value: "system", label: t("settings.display.theme.system") },
    { value: "light", label: t("settings.display.theme.light") },
    { value: "dark", label: t("settings.display.theme.dark") },
  ];
  return (
    <Choice
      page={page}
      label={t("settings.display.theme")}
      about={t("settings.display.theme.about")}
      options={options}
      value={choice}
      onChoose={(value) => {
        keepThemeChoice(options.find((o) => o.value === value)?.value ?? "system");
        return Promise.resolve();
      }}
    />
  );
}

/**
 * The device's choice of how much the app moves (the device's, reduced, or in full), kept on this device and applied
 * at once (@my/platform's motion.ts).
 */
function Motion({ t }: { t: T }) {
  const choice = useSyncExternalStore(watchMotionChoice, readMotionChoice, () => "system" as const);
  const options: readonly { value: MotionChoice; label: string }[] = [
    { value: "system", label: t("settings.display.motion.system") },
    { value: "reduce", label: t("settings.display.motion.reduce") },
    { value: "full", label: t("settings.display.motion.full") },
  ];
  return (
    <Choice
      page={page}
      label={t("settings.display.motion")}
      about={t("settings.display.motion.about")}
      options={options}
      value={choice}
      onChoose={(value) => {
        keepMotionChoice(options.find((o) => o.value === value)?.value ?? "system");
        return Promise.resolve();
      }}
    />
  );
}

/**
 * The device's choice of how large the pictures of a post are drawn (large, or small), kept on this device and applied
 * at once (@my/platform's picture-size.ts).
 */
function PictureSize({ t }: { t: T }) {
  const choice = useSyncExternalStore(watchPictureSizeChoice, readPictureSizeChoice, () => "large" as const);
  const options: readonly { value: PictureSizeChoice; label: string }[] = [
    { value: "large", label: t("settings.display.picture_size.large") },
    { value: "small", label: t("settings.display.picture_size.small") },
  ];
  return (
    <Choice
      page={page}
      label={t("settings.display.picture_size")}
      about={t("settings.display.picture_size.about")}
      options={options}
      value={choice}
      onChoose={(value) => {
        keepPictureSizeChoice(options.find((o) => o.value === value)?.value ?? "large");
        return Promise.resolve();
      }}
    />
  );
}

/**
 * The device's choice to keep the post composer on the timelines from a tablet's width, off unless chosen, kept on this device
 * and applied at once (@my/platform's composer-on-screen.ts). It shows on a phone too, where its line says that it
 * changes nothing.
 */
function ComposerOnScreen({ t }: { t: T }) {
  const on = useSyncExternalStore(watchComposerOnScreen, readComposerOnScreen, () => false);
  return (
    <Toggle
      page={page}
      label={t("settings.display.composer_on_screen")}
      about={t("settings.display.composer_on_screen.about")}
      on={on}
      onChange={(chosen) => {
        keepComposerOnScreen(chosen);
        return Promise.resolve();
      }}
    />
  );
}

/** The sections of the screen, once the preferences are read. */
function Sections({ preferences, languages }: { preferences: Preferences; languages: readonly string[] }) {
  const { locale } = useLocale();
  const { t, lang } = stringsIn(locale);
  const instance = useInstance();
  const update = useUpdatePreferences();
  const change = (c: PreferencesChange) => update(c);
  const follows = t("settings.display.browser");
  const visibility = preferences.default_visibility;
  const postLanguage = preferences.default_post_language;
  // Where the server itself requires a description of media, the account's own switch decides nothing.
  const serverRequires = instance?.limits.require_media_description === true;
  return (
    <>
      <SettingsSection heading={t("settings.display.section.region")}>
        <Choice
          page={page}
          label={t("settings.display.language")}
          about={t("settings.display.language.about")}
          options={[
            { value: browser, label: follows },
            ...(preferences.locale_follows_browser
              ? displayLanguages(languages)
              : withLanguage(displayLanguages(languages), chosenLanguage(preferences.locale, languages))),
          ]}
          value={preferences.locale_follows_browser ? browser : chosenLanguage(preferences.locale, languages)}
          onChoose={(value) => change(value === browser ? { locale_follows_browser: true } : { locale: value })}
        />
        <Choice
          page={page}
          label={t("settings.display.time_zone")}
          options={[
            { value: browser, label: follows },
            ...(preferences.time_zone_follows_browser
              ? timeZoneOptions(locale, t)
              : withTimeZone(timeZoneOptions(locale, t), preferences.time_zone)),
          ]}
          value={preferences.time_zone_follows_browser ? browser : preferences.time_zone}
          onChoose={(value) => change(value === browser ? { time_zone_follows_browser: true } : { time_zone: value })}
        />
      </SettingsSection>
      <SettingsSection heading={t("settings.display.section.display")}>
        <Theme t={t} />
        <Motion t={t} />
        <PictureSize t={t} />
        <Choice
          page={page}
          label={t("settings.display.link_cards")}
          options={[
            { value: "large" satisfies LinkCardSize, label: t("settings.display.link_cards.large") },
            { value: "small" satisfies LinkCardSize, label: t("settings.display.link_cards.small") },
          ]}
          value={preferences.link_card_size}
          onChoose={(value) => change({ link_card_size: value === "small" ? "small" : "large" })}
        />
        <ComposerOnScreen t={t} />
      </SettingsSection>
      <SettingsSection heading={t("settings.display.section.navigation")}>
        <SettingsList label={t("settings.display.section.navigation")}>
          <SettingsListRow
            title={t("settings.navigation.title")}
            caption={t("settings.navigation.door")}
            href={`${page}/navigation`}
          />
        </SettingsList>
      </SettingsSection>
      <SettingsSection heading={t("settings.display.section.posts")} about={t("settings.display.section.posts.about")}>
        <Choice
          page={page}
          label={t("settings.display.audience")}
          about={t(`compose.visibility.${visibility}.about` as MessageId, { server: instance?.domain ?? "" })}
          options={visibilityOptions(visibility, instance?.single_user_account !== undefined, t)}
          value={visibility}
          onChoose={(value) => change({ default_visibility: value as Visibility })}
        />
        <Choice
          page={page}
          label={t("settings.display.post_language")}
          options={[
            { value: undetermined, label: t("settings.display.post_language.display") },
            ...(postLanguage === undetermined
              ? languageOptions(lang)
              : withLanguage(languageOptions(lang), postLanguage)),
          ]}
          value={postLanguage}
          onChoose={(value) => change({ default_post_language: value })}
        />
        <Toggle
          page={page}
          label={t("settings.display.media_description")}
          about={t("settings.display.media_description.about")}
          on={serverRequires || preferences.require_media_description}
          fixed={serverRequires ? t("settings.display.media_description.server") : undefined}
          onChange={(on) => change({ require_media_description: on })}
        />
      </SettingsSection>
      <SettingsSection
        heading={t("settings.display.section.interactions")}
        about={t("settings.display.section.interactions.about")}
      >
        <InteractionDefaults
          policy={preferences.default_interaction_policy}
          onChange={(kind, choice) => change({ default_interaction_policy: { [kind]: ruleOf(choice) } })}
          t={t}
        />
      </SettingsSection>
      <SettingsSection heading={t("settings.display.section.timelines")}>
        <TimelineLanguages
          chosen={preferences.timeline_languages}
          onChange={(timeline_languages) => change({ timeline_languages })}
          lang={lang}
          t={t}
        />
        <Toggle
          page={page}
          label={t("settings.display.auto_insert")}
          about={t("settings.display.auto_insert.about")}
          on={preferences.timeline_auto_insert}
          onChange={(on) => change({ timeline_auto_insert: on })}
        />
      </SettingsSection>
    </>
  );
}

/** The screen of the entry: its sections once the preferences are read, and until then that it loads or failed. */
export function DisplaySettings({ back, languages }: SettingsEntryProps) {
  const { t } = stringsIn(useLocale().locale);
  const preferences = usePreferences();
  const { status, retry } = usePreferencesRead();
  return (
    <SettingsScreen
      icon="display"
      title={t("settings.entry.display")}
      back={back}
      notice={
        preferences === undefined ? (
          <ReadingNotice status={status === "failed" ? "failed" : "loading"} retry={retry} />
        ) : undefined
      }
    >
      {preferences !== undefined && <Sections preferences={preferences} languages={languages} />}
    </SettingsScreen>
  );
}
