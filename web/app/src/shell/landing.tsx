// SPDX-License-Identifier: AGPL-3.0-only

// The landing page, at / for a visitor without a session (ADR-0028 §2, ADR-0059 §8): the server's front page, a page
// of its own outside the app's frame, for a visitor deciding whether to join. A bar keeps the server's mark, Sign in
// and, while the server takes new accounts, Join within reach down the whole page. The hero introduces the server
// around its own picture (its thumbnail: a wide one as the banner, another beside the introduction, and without one a
// glimpse of sample posts), with its address, its name, its summary, the account the registration mode allows (Create
// an account while anyone may ask for one, with a line on what it takes; Create an account with an invite where one is
// needed; on a server that takes none, that it takes none, Sign in standing in the bar alone) and its counts (GET
// /instance/overview, while the instance shows them). Then a tour, each section a few words beside a scene of sample
// content (landing-scenes.tsx), of what this server has and no more: talking, and, each while it is on, voice chat
// rooms, events, the fediverse (unless the operator hides it, and only where the server federates both ways), the
// phone, the rules and who looks after the place, and how the server is paid for; tiles of what else a member can do
// (unless the operator hides them); a band that asks to join, with the local timeline to read first where it is shown
// to everyone; and the footer, which links the server's documents, its source code (AGPL-3.0 §13) and its status
// page, and the about page where the tour has no section on who looks after the place. A one-person server shows its operator's profile at / instead (ADR-0152 §7), in the app's frame.

import { aboutPagePath, costsPagePath, privacyPagePath, termsPagePath } from "@my/app-components";
import {
  financePublished,
  useCustomEmojis,
  useInstance,
  useInstanceCounts,
  useStatusPageUrl,
  useSupporterPlans,
  useTipAmounts,
  type Instance,
} from "@my/app-data";
import {
  LandingActions,
  LandingFacts,
  LandingFooter,
  LandingFrame,
  LandingHero,
  LandingIntro,
  LandingJoin,
  LandingSection,
  LandingTiles,
  LinkButton,
  ServerMark,
  useLocale,
} from "@my/design-system";
import { useEffect, type ReactNode } from "react";
import { useStrings } from "../locale";
import type { MessageId } from "../messages.gen";
import { signInPath, signUpPath } from "../sign-in";
import { useLandingSamples } from "./landing-samples";
import {
  EventScene,
  FediverseScene,
  Glimpse,
  PhoneScene,
  RulesScene,
  SustainScene,
  TalkScene,
  VoiceScene,
} from "./landing-scenes";
import { pageServer, wordmark } from "./pages";
import { placeOf } from "./places";

/** What the account part of the landing page offers in a registration mode. */
export type AccountOffer = {
  /** The words of the primary action that asks for an account, if the visitor may ask for one; else signing in is. */
  readonly signUp?: MessageId;
  /** The line on what an account takes, if anything but the form. */
  readonly note?: MessageId;
};

/** The account part of the landing page in the registration mode `mode`. */
export function accountOffer(mode: Instance["registrations"]["mode"]): AccountOffer {
  switch (mode) {
    case "open":
      return { signUp: "app.landing_sign_up" };
    case "approval":
      return { signUp: "app.landing_sign_up", note: "app.landing_approval" };
    case "invite":
      return { signUp: "app.landing_sign_up_invite", note: "app.landing_invite" };
    case "closed":
      return { note: "app.landing_closed" };
  }
}

/** A thing a member can do on this server, which a tile of the landing page shows: its name and its sentence. */
export type Feature = { readonly key: string; readonly name: MessageId; readonly text: MessageId };

/**
 * What else a member can do on the server, besides what the tour shows: what every server has (polls, content
 * warnings, quotes), then what not every server of the fediverse offers, of what is on here.
 */
export function landingFeatures(instance: Instance): readonly Feature[] {
  const all: readonly (Feature & { on: boolean })[] = [
    { key: "polls", name: "app.landing_feature_polls_name", text: "app.landing_feature_polls", on: true },
    { key: "cw", name: "app.landing_feature_cw_name", text: "app.landing_feature_cw", on: true },
    { key: "quotes", name: "app.landing_feature_quotes_name", text: "app.landing_feature_quotes", on: true },
    {
      key: "articles",
      name: "app.landing_feature_articles_name",
      text: "app.landing_feature_articles",
      on: instance.article_authoring === "everyone",
    },
    {
      key: "search",
      name: "app.search",
      text: "app.landing_feature_search",
      on: instance.full_text_search.available,
    },
    {
      key: "translation",
      name: "app.landing_feature_translation_name",
      text: "app.landing_feature_translation",
      on: instance.translation.providers.length > 0,
    },
  ];
  return all.filter((f) => f.on).map(({ key, name, text }) => ({ key, name, text }));
}

/** The address of the local timeline, which a visitor reads where the server shows it to everyone. */
const localPath = placeOf("local").href;

/** Whether the tour has the section on who looks after the place, which links the about page: with rules or a contact. */
function looksAfter(instance: Instance): boolean {
  return instance.rules.length > 0 || instance.contact?.account !== undefined;
}

/**
 * The footer: the about page where no section of the tour links it, then the server's documents, its source code, and
 * its status page, each when it has one.
 */
function Footer({ instance }: { instance: Instance | undefined }) {
  const t = useStrings();
  const statusPage = useStatusPageUrl();
  const links = [
    ...(instance === undefined || looksAfter(instance) ? [] : [{ href: aboutPagePath, label: t("app.landing_about") }]),
    // The app's own pages of the documents, which the instance's addresses are, opened in place.
    ...(instance?.terms_url === undefined ? [] : [{ href: termsPagePath, label: t("app.footer_terms") }]),
    ...(instance?.privacy_policy_url === undefined ? [] : [{ href: privacyPagePath, label: t("app.footer_privacy") }]),
    ...(instance === undefined ? [] : [{ href: instance.source_url, label: t("app.landing_source") }]),
    ...(statusPage === undefined ? [] : [{ href: statusPage, label: t("app.status_page") }]),
  ];
  return <LandingFooter label={t("app.footer")} links={links} />;
}

/** The server's counts, while it shows them: its members, and their public posts of the last 7 days. */
function Counts() {
  const t = useStrings();
  const { locale } = useLocale();
  const counts = useInstanceCounts();
  if (counts === undefined) return null;
  const number = new Intl.NumberFormat(locale);
  const week = counts.daily_posts.reduce((a, b) => a + b, 0);
  return (
    <LandingFacts
      items={[
        { figure: number.format(counts.members), label: t("app.landing_members", { count: counts.members }) },
        { figure: number.format(week), label: t("app.landing_week_posts", { count: week }) },
      ]}
    />
  );
}

/**
 * The way to an account the registration mode offers, and the line on what an account takes; on a server that takes
 * none, that line alone. `label` names it as a part of the page; without one it stands in the band that asks to join.
 */
function Account({ instance, label }: { instance: Instance; label?: string }) {
  const t = useStrings();
  const offer = accountOffer(instance.registrations.mode);
  return (
    <LandingActions
      label={label}
      centered={label === undefined}
      note={offer.note === undefined ? undefined : t(offer.note)}
    >
      {offer.signUp !== undefined && (
        <LinkButton href={signUpPath} kind="primary">
          {t(offer.signUp)}
        </LinkButton>
      )}
    </LandingActions>
  );
}

/** The ways members pay toward the server: its supporter plans, and the amounts of a tip, each while it is on. */
function useSustained(instance: Instance) {
  const plans = useSupporterPlans(instance.supporters_enabled).plans;
  const amounts = useTipAmounts(instance.tips_enabled).amounts;
  // A supporter program whose plans were read and are none offers no way to pay.
  const byPlan = instance.supporters_enabled && (plans === undefined || plans.length > 0);
  const ways = byPlan && instance.tips_enabled ? "both" : byPlan ? "plans" : instance.tips_enabled ? "tips" : undefined;
  return { ways, plans: plans ?? [], amounts: amounts ?? [] } as const;
}

type Section = {
  readonly key: string;
  readonly heading: string;
  readonly lines: readonly string[];
  readonly link?: { href: string; label: string } | undefined;
  readonly scene: ReactNode;
};

/**
 * The tour: a section for each thing this server has, in the order of a visitor's story, each a few words beside its
 * scene, the scene on the other side each time.
 */
function Tour({ instance }: { instance: Instance }) {
  const t = useStrings();
  const custom = useCustomEmojis().length > 0;
  const sustained = useSustained(instance);
  const books = financePublished(instance);
  const { domain } = instance;
  const local = instance.timelines.local === "everyone";
  const all: readonly (Section | false)[] = [
    {
      key: "talk",
      heading: t("app.landing_talk_heading"),
      lines: [t("app.landing_talk_post", { custom: custom ? "yes" : "no" }), t("app.landing_talk_home")],
      link: local ? { href: localPath, label: t("app.landing_local") } : undefined,
      scene: <TalkScene domain={domain} custom={custom} />,
    },
    instance.voice_enabled && {
      key: "voice",
      heading: t("app.landing_voice_heading"),
      lines: [t("app.landing_voice_join"), t("app.landing_voice_hand")],
      scene: <VoiceScene />,
    },
    instance.event_creators === "everyone" && {
      key: "events",
      heading: t("app.landing_events_heading"),
      lines: [t("app.landing_events_plan"), t("app.landing_events_place")],
      scene: <EventScene domain={domain} />,
    },
    // The words say that people follow each other across servers: only a server that federates both ways shows them.
    instance.landing_fediverse_explanation &&
      instance.federation.mode === "both" && {
        key: "fediverse",
        heading: t("app.landing_fediverse_heading"),
        lines: [t("app.landing_fediverse_follow"), t("app.landing_fediverse_neighbors")],
        scene: <FediverseScene domain={domain} custom={custom} />,
      },
    {
      key: "phone",
      heading: t("app.landing_phone_heading"),
      lines: [
        t("app.landing_phone_install"),
        ...(instance.push_server_key === undefined ? [] : [t("app.landing_phone_push")]),
      ],
      scene: <PhoneScene domain={domain} />,
    },
    looksAfter(instance) && {
      key: "rules",
      heading: t("app.landing_rules_heading"),
      lines: [
        t("app.landing_rules_moderation", { rules: instance.rules.length > 0 ? "yes" : "no" }),
        t("app.landing_rules_safety"),
      ],
      link: { href: aboutPagePath, label: t("app.landing_about") },
      scene: <RulesScene instance={instance} domain={instance.domain} />,
    },
    sustained.ways !== undefined && {
      key: "sustain",
      heading: t("app.landing_sustain_heading"),
      lines: [
        t("app.landing_sustain_pay", { ways: sustained.ways }),
        ...(books.costs === null
          ? []
          : [t("app.landing_sustain_books", { income: books.income === null ? "no" : "yes" })]),
      ],
      link: books.costs === null ? undefined : { href: costsPagePath, label: t("app.finance_public") },
      scene: <SustainScene meter={instance.funding_meter} plans={sustained.plans} amounts={sustained.amounts} />,
    },
  ];
  return (
    <>
      {all
        .filter((section) => section !== false)
        .map((section, i) => (
          <LandingSection
            key={section.key}
            heading={section.heading}
            lines={section.lines}
            link={section.link}
            flip={i % 2 === 1}
          >
            {section.scene}
          </LandingSection>
        ))}
    </>
  );
}

/** What else a member can do here, a tile each: a sample of its screen over its name and its sentence. */
function Tiles({ instance }: { instance: Instance }) {
  const t = useStrings();
  const samples = useLandingSamples(instance.domain);
  return (
    <LandingTiles
      heading={t("app.landing_features_heading")}
      items={landingFeatures(instance).map((f) => ({
        key: f.key,
        name: t(f.name),
        text: t(f.text),
        sample: samples[f.key],
      }))}
    />
  );
}

/**
 * The band at the page's end. On a server that takes accounts it asks to join, with the way in and the places to look
 * at first. On one closed to them it says so under the server's name and leads to the local timeline, and is absent
 * where a visitor may not read that timeline.
 */
function Join({ instance }: { instance: Instance }) {
  const t = useStrings();
  const offer = accountOffer(instance.registrations.mode);
  const readable = instance.timelines.local === "everyone";
  if (offer.signUp === undefined) {
    if (!readable || offer.note === undefined) return null;
    return (
      <LandingJoin heading={instance.name} text={t(offer.note)}>
        <LandingActions centered>
          <LinkButton href={localPath} kind="primary">
            {t("app.landing_local")}
          </LinkButton>
        </LandingActions>
      </LandingJoin>
    );
  }
  return (
    <LandingJoin
      heading={t("app.landing_join_heading", { name: instance.name })}
      text={t("app.landing_join_text")}
      look={{
        label: t("app.landing_without_account"),
        links: readable ? [{ href: localPath, label: t("app.landing_local") }] : [],
      }}
    >
      <Account instance={instance} />
    </LandingJoin>
  );
}

/** The glimpse of the place that stands in the hero of a server without a picture of its own. */
function HeroGlimpse({ domain }: { domain: string }) {
  return <Glimpse domain={domain} custom={useCustomEmojis().length > 0} />;
}

/**
 * The landing page: the bar, the hero around the server's picture, the tour of what the server has, the tiles, the
 * band that asks to join, and the footer.
 */
export function Landing({
  serverName,
}: {
  /** The server's name, which stands for it until the instance answered. */
  serverName: string;
}) {
  const t = useStrings();
  const instance = useInstance();
  const server = pageServer(instance, serverName);
  useEffect(() => {
    document.title = server.name;
  }, [server.name]);
  const takes = instance !== undefined && accountOffer(instance.registrations.mode).signUp !== undefined;
  const thumbnail = instance?.thumbnail;
  return (
    <LandingFrame
      mark={<ServerMark server={server} wordmark={wordmark} size="line" />}
      actions={
        instance !== undefined && (
          <>
            <LinkButton href={signInPath} kind={takes ? "secondary" : "primary"}>
              {t("app.sign_in_action")}
            </LinkButton>
            {takes && (
              <LinkButton href={signUpPath} kind="primary">
                {t("app.landing_join")}
              </LinkButton>
            )}
          </>
        )
      }
      footer={<Footer instance={instance} />}
    >
      <LandingHero
        picture={
          thumbnail === undefined
            ? undefined
            : { src: thumbnail.url, width: thumbnail.width, height: thumbnail.height, alt: thumbnail.alt }
        }
        intro={
          <LandingIntro address={instance?.domain} name={server.name} summary={server.description}>
            {instance !== undefined && <Account instance={instance} label={t("app.landing_account")} />}
          </LandingIntro>
        }
        facts={<Counts />}
        glimpse={instance !== undefined && <HeroGlimpse domain={instance.domain} />}
      />
      {instance !== undefined && (
        <>
          <Tour instance={instance} />
          {instance.landing_features && <Tiles instance={instance} />}
          <Join instance={instance} />
        </>
      )}
    </LandingFrame>
  );
}
