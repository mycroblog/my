// SPDX-License-Identifier: AGPL-3.0-only

import { EventScene, FediverseScene, Glimpse, PhoneScene, TalkScene, VoiceScene } from "@my/app/scenes";
import { loadStrings } from "@my/app/strings";
import {
  I18nProvider,
  LandingActions,
  LandingHero,
  LandingIntro,
  LandingJoin,
  LandingSection,
  LinkButton,
} from "@my/design-system";
import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const scenes = {
  talk: () => <TalkScene custom />,
  voice: () => <VoiceScene />,
  event: () => <EventScene />,
  fediverse: () => <FediverseScene domain="mycroblog.example" custom />,
  phone: () => <PhoneScene />,
} satisfies Record<string, () => ReactNode>;

export type SceneName = keyof typeof scenes;

async function markup(locale: string, node: ReactNode): Promise<string> {
  await loadStrings(locale);
  return renderToStaticMarkup(<I18nProvider locale={locale}>{node}</I18nProvider>);
}

export type HeroAction = { text: string; href: string; primary: boolean };

export const renderHero = (
  locale: string,
  hero: { title: string; tagline?: string | undefined; actions: readonly HeroAction[] },
): Promise<string> =>
  markup(
    locale,
    <LandingHero
      intro={
        <LandingIntro name={hero.title} summary={hero.tagline}>
          <LandingActions>
            {hero.actions.map((action) => (
              <LinkButton key={action.href} href={action.href} kind={action.primary ? "primary" : "secondary"}>
                {action.text}
              </LinkButton>
            ))}
          </LandingActions>
        </LandingIntro>
      }
      glimpse={<Glimpse custom />}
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
      <LandingActions centered>
        {closing.actions.map((action) => (
          <LinkButton key={action.href} href={action.href} kind={action.primary ? "primary" : "secondary"}>
            {action.text}
          </LinkButton>
        ))}
      </LandingActions>
    </LandingJoin>,
  );
