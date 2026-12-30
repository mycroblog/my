// SPDX-License-Identifier: AGPL-3.0-only

import {
  BooksScene,
  EventScene,
  ExtendScene,
  FediverseScene,
  ModerationScene,
  PhoneScene,
  ProductGlimpse,
  ScaleScene,
  SupportersScene,
  TalkScene,
  TourTiles,
  VoiceScene,
} from "@my/app/scenes";
import { loadStrings } from "@my/app/strings";
import {
  I18nProvider,
  LandingActions,
  LandingHero,
  LandingIntro,
  LandingJoin,
  LandingSection,
  LinkButton,
  raisedSurface,
} from "@my/design-system";
import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const scenes = {
  talk: () => <TalkScene custom />,
  voice: () => <VoiceScene />,
  event: () => <EventScene />,
  fediverse: () => <FediverseScene domain="mycroblog.example" custom />,
  phone: () => <PhoneScene />,
  moderation: () => <ModerationScene />,
  supporters: () => <SupportersScene />,
  books: () => <BooksScene />,
  scale: () => <ScaleScene />,
  extend: () => <ExtendScene />,
} satisfies Record<string, () => ReactNode>;

export type SceneName = keyof typeof scenes;

/** The elements that have no end tag. */
const voids = new Set([
  "area",
  "base",
  "br",
  "col",
  "embed",
  "hr",
  "img",
  "input",
  "link",
  "meta",
  "source",
  "track",
  "wbr",
]);

/**
 * The markup without the addresses of the links inside its pictures (the `inert` parts): a sample's link leads to a
 * page of a server, which this site does not have, and a crawler follows what a reader cannot reach.
 */
function withoutSampleLinks(html: string): string {
  let depth = 0;
  return html.replace(
    /<(\/?)([a-zA-Z][\w:-]*)([^>]*?)(\/?)>/g,
    (tag: string, end: string, name: string, attributes: string, closed: string) => {
      const opens = end === "" && closed === "" && !voids.has(name);
      if (depth === 0) {
        if (opens && /\sinert(?:=|\s|$)/.test(attributes)) depth = 1;
        return tag;
      }
      if (end !== "") depth -= 1;
      else if (opens) depth += 1;
      return name === "a" ? tag.replace(/\shref="[^"]*"/, "") : tag;
    },
  );
}

async function markup(locale: string, node: ReactNode): Promise<string> {
  await loadStrings(locale);
  return withoutSampleLinks(renderToStaticMarkup(<I18nProvider locale={locale}>{node}</I18nProvider>));
}

export type HeroAction = { text: string; href: string; primary: boolean };

const button = (action: HeroAction) => (
  <LinkButton key={action.href} href={action.href} kind={action.primary ? "primary" : "secondary"}>
    {action.text}
  </LinkButton>
);

export const renderHero = (
  locale: string,
  hero: {
    title: string;
    tagline?: string | undefined;
    actions: readonly HeroAction[];
    /** The action on a line of its own under the others. */
    below?: HeroAction | undefined;
  },
): Promise<string> =>
  markup(
    locale,
    <LandingHero
      intro={
        <LandingIntro name={hero.title} summary={hero.tagline}>
          {/* The band is raised: a secondary button on it takes the page's surface. */}
          <div {...raisedSurface}>
            <LandingActions below={hero.below && button(hero.below)}>{hero.actions.map(button)}</LandingActions>
          </div>
        </LandingIntro>
      }
      glimpse={<ProductGlimpse />}
    />,
  );

export const renderSection = (
  locale: string,
  section: {
    heading: string;
    lines: readonly string[];
    link?: { href: string; label: string } | undefined;
    flip: boolean;
    scene: SceneName;
  },
): Promise<string> =>
  markup(
    locale,
    <LandingSection heading={section.heading} lines={section.lines} link={section.link} flip={section.flip}>
      {scenes[section.scene]()}
    </LandingSection>,
  );

export const renderClosing = (
  locale: string,
  closing: { heading: string; text: string; actions: readonly HeroAction[] },
): Promise<string> =>
  markup(
    locale,
    <LandingJoin heading={closing.heading} text={closing.text}>
      <div {...raisedSurface}>
        <LandingActions centered>{closing.actions.map(button)}</LandingActions>
      </div>
    </LandingJoin>,
  );

export const renderTiles = (locale: string, heading: string): Promise<string> =>
  markup(locale, <TourTiles heading={heading} />);
