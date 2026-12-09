// SPDX-License-Identifier: AGPL-3.0-only

// Options for the landing page of a server at / (#4007), for the decider's pick (ADR-0168 §1): three structures of one
// tour of the server for a visitor deciding whether to join it, in the order of their story: what people post here,
// what they do together, who is here, the rules, the fediverse, how the server is sustained, and joining. Each section
// is a short heading and two lines beside a picture in one portrait frame: the app's own parts drawing made-up content
// (posts, people, a room, an event: never the content of the server's members, even public, who did not ask to
// advertise it), or what the operator chose to publish (its rules, its funding meter, its plans); the instance's
// settings decide which sections appear. `tour` alternates its sections down one column; `split` keeps the server and
// joining in a panel at the start while the tour scrolls beside it; `feed` opens with the posts beside the server's
// introduction and shows the rest as a grid. The words are drafts for the copy role. Grey shows them in greys only;
// Colour in the product's own colours.

import { AccountLine, Post, type PostAccount, type PostStatus } from "@my/app-components";
import { useInstance, useInstanceCounts, useSupporterPlans, type Instance } from "@my/app-data";
import { FundingMeterView } from "@my/app-features";
import {
  FediverseFigure,
  FigureTiles,
  FormText,
  LandingSummary,
  LinkButton,
  Money,
  PlanCard,
  PlanList,
  ServerMark,
  useLocale,
} from "@my/design-system";
import { Options } from "@my/devtools/options";
import { fakeHost } from "@my/e2e/fake";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { VisitorPart, type Fake } from "./app.samples";
import { useStrings } from "./locale";
import { accountOffer } from "./shell/landing";
import { useLandingSamples } from "./shell/landing-samples";
import { pageServer, wordmark } from "./shell/pages";
import { signInPath, signUpPath } from "./sign-in";

/** The layout of the options, in the tokens' own properties; a story may style its own elements to stand them. */
const css = `
.lp { box-sizing: border-box; min-height: 100dvh; background: var(--color-surface); color: var(--color-text);
  font-family: var(--font-sans); font-size: var(--text-body); line-height: var(--text-body--line-height);
  padding: 1.5rem var(--shell-edge) 2rem; }
.lp *, .lp *::before, .lp *::after { box-sizing: border-box; }
.lp h2 { margin: 0; font-size: var(--text-heading); line-height: var(--text-heading--line-height);
  font-weight: var(--text-heading--font-weight); }
.lp p { margin: 0; }
.lp-muted { color: var(--color-muted-text); }
.lp-col { max-width: 62rem; margin-inline: auto; display: grid; gap: 4rem; }
.lp-intro { display: grid; gap: 1.25rem; align-content: start; }
.lp-banner { width: 100%; aspect-ratio: 3 / 1; object-fit: cover; border-radius: var(--radius-overlay); }
.lp-headrow { display: flex; align-items: center; justify-content: space-between; gap: 1rem; }
.lp-join { display: grid; gap: 0.5rem; justify-items: start; }
.lp-text { display: grid; gap: 0.5rem; align-content: center; min-width: 0; }
.lp-text .lp-lines { display: grid; gap: 0.25rem; }
.lp-text a { color: var(--color-accent-text); font-weight: 600; }
/* The picture: one portrait frame for every section, a phone's width of the app on its raised surface. */
.lp-pic { width: 100%; max-width: 22.5rem; justify-self: center; aspect-ratio: 3 / 4; overflow: hidden;
  border-radius: var(--radius-overlay); background: var(--color-surface-raised); padding: 0.75rem; }
.lp-screen { height: 100%; overflow: hidden; border-radius: var(--radius-control); background: var(--color-surface);
  padding: 0.75rem; display: grid; gap: 1rem; align-content: start;
  mask-image: linear-gradient(to bottom, black 88%, transparent); }
.lp-screen-center { align-content: center; }
.lp-label { font-weight: var(--text-title--font-weight); font-size: var(--text-title); }
.lp-rules { margin: 0; padding: 0; list-style: none; display: grid; gap: 0.75rem; }
.lp-rules li { display: flex; gap: 0.5rem; align-items: baseline; }
.lp-people { display: grid; gap: 0.25rem; }
.lp-role { font-size: var(--text-caption); color: var(--color-muted-text); padding-inline-start: 0.25rem; }
.lp-section { display: grid; gap: 1.5rem; align-items: center; }
.lp-footer { font-size: var(--text-caption); color: var(--color-muted-text); display: flex; gap: 1rem; flex-wrap: wrap; }

/* tour: one column, from a tablet each section's text beside its picture, the picture on the other side each time. */
@media (min-width: 40rem) {
  .lp-tour .lp-section { grid-template-columns: minmax(0, 1fr) 20rem; gap: 3rem; }
  .lp-tour .lp-section:nth-of-type(even) { grid-template-columns: 20rem minmax(0, 1fr); }
  .lp-tour .lp-section:nth-of-type(even) .lp-text { order: 2; }
  .lp-tour .lp-intro { max-width: 36rem; }
}

/* split: the server and joining in a panel at the start, which stays while the tour scrolls at the end. */
.lp-split .lp-panel { display: grid; gap: 1.25rem; align-content: start; }
@media (min-width: 40rem) {
  .lp-split .lp-section { grid-template-columns: minmax(0, 1fr) 18rem; gap: 2rem; }
}
@media (min-width: 68.75rem) {
  .lp-split { padding-block: 0; }
  .lp-split .lp-col { max-width: 80rem; grid-template-columns: 5fr 7fr; gap: 3rem; align-items: start; }
  .lp-split .lp-panel { position: sticky; top: 0; min-height: 100dvh; padding: 4rem 2.5rem;
    background: var(--color-surface-raised); align-content: center; }
  .lp-split .lp-tourcol { display: grid; gap: 4rem; padding-block: 4rem; }
}
.lp-split .lp-tourcol { display: grid; gap: 4rem; }

/* feed: the server's posts beside its introduction, then the rest in a grid of pictures over their words. */
@media (min-width: 40rem) {
  .lp-feed .lp-hero { grid-template-columns: minmax(0, 1fr) 20rem; gap: 3rem; align-items: center; }
}
.lp-feed .lp-hero { display: grid; gap: 1.5rem; }
.lp-feed .lp-grid { display: grid; gap: 2.5rem 1.5rem;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 17rem), 1fr)); }
.lp-feed .lp-card { display: grid; gap: 1rem; align-content: start; }
.lp-feed .lp-card .lp-pic { max-width: none; }
.lp-feed .lp-card h2 { font-size: var(--text-title); line-height: var(--text-title--line-height); }
`;

/** A section's picture: the app's own parts at a phone's width, shown and not used. */
function Picture({ children, center = false }: { children: ReactNode; center?: boolean }) {
  return (
    <div className="lp-pic" aria-hidden="true" inert>
      <div className={center ? "lp-screen lp-screen-center" : "lp-screen"}>{children}</div>
    </div>
  );
}

/** A section's words: its heading, two lines, and where it leads, if anywhere. */
function Words({ heading, lines, link }: { heading: string; lines: readonly string[]; link?: string | undefined }) {
  return (
    <div className="lp-text">
      <h2>{heading}</h2>
      <div className="lp-lines">
        {lines.map((line) => (
          <p key={line} className="lp-muted">
            {line}
          </p>
        ))}
      </div>
      {link !== undefined && (
        <p>
          <a href="#">{link}</a>
        </p>
      )}
    </div>
  );
}

/** One section of the tour, the key it is known by, and its words and picture. */
type Section = {
  key: string;
  heading: string;
  lines: readonly string[];
  link?: string | undefined;
  picture: ReactNode;
};

const hour = 3_600_000;

/** A made-up person of the samples on the server at `domain`: no one's real account. */
function person(username: string, name: string, domain: string): PostAccount {
  return { id: `sample-${username}`, username, acct: username, domain, display_name: name, emojis: [] };
}

/** A made-up public post of the samples, written `ago` ms ago, with its counts of replies, boosts and favourites. */
function samplePost(id: string, account: PostAccount, text: string, ago: number, counts: readonly number[]) {
  return {
    id: `sample-${id}`,
    account,
    content: `<p>${text}</p>`,
    spoiler_text: "",
    visibility: "public",
    language: "en",
    created_at: new Date(Date.now() - ago).toISOString(),
    media_attachments: [],
    mentions: [],
    emojis: [],
    replies_count: counts[0] ?? 0,
    boosts_count: counts[1] ?? 0,
    favourites_count: counts[2] ?? 0,
    reactions: [],
  } satisfies PostStatus;
}

/** The made-up people of the samples, on the server at `domain`. */
function samplePeople(domain: string) {
  return {
    mika: person("mika", "Mika", domain),
    ren: person("ren", "Ren", domain),
    aoi: person("aoi", "Aoi", domain),
    noor: person("noor", "Noor", domain),
  };
}

/** Posts as the timeline draws them, made up for the page: never the server's own, whose people did not ask for it. */
function SamplePosts({ domain }: { domain: string }) {
  const p = samplePeople(domain);
  const bread = "First loaf from the new starter. The crumb is finally open!";
  const walk = "Morning walk by the river. Who is in for the cleanup on Saturday?";
  const book = "Halfway through the book club pick. No spoilers, please.";
  return (
    <>
      <Post status={samplePost("bread", p.mika, bread, hour / 2, [3, 1, 12])} />
      <Post status={samplePost("walk", p.ren, walk, 2 * hour, [5, 2, 8])} />
      <Post status={samplePost("book", p.aoi, book, 5 * hour, [2, 0, 6])} />
    </>
  );
}

/** People as the app lists them, made up for the page, the one who runs the server first. */
function SamplePeople({ domain }: { domain: string }) {
  const p = samplePeople(domain);
  return (
    <div className="lp-people">
      <AccountLine account={p.mika} />
      <span className="lp-role">Runs this server</span>
      <AccountLine account={p.ren} />
      <AccountLine account={p.aoi} />
      <AccountLine account={p.noor} />
    </div>
  );
}

/** The rules in effect, numbered, as the about page draws them, the first five. */
function Rules({ rules }: { rules: Instance["rules"] }) {
  return (
    <ol className="lp-rules">
      {rules.slice(0, 5).map((rule, i) => (
        <li key={rule.id}>
          <span className="lp-muted">{i + 1}</span>
          <span>{rule.text}</span>
        </li>
      ))}
    </ol>
  );
}

/** The voice rooms and the events, as the column beside the timeline shows them: made-up samples, never the server's. */
function Together({ domain, voice, events }: { domain: string; voice: boolean; events: boolean }) {
  const t = useStrings();
  const samples = useLandingSamples(domain);
  return (
    <>
      {voice && (
        <>
          <span className="lp-label">{t("app.voice_rooms")}</span>
          {samples.voice}
        </>
      )}
      {events && (
        <>
          <span className="lp-label">{t("app.events_place")}</span>
          {samples.events}
        </>
      )}
    </>
  );
}

/** The funding meter of the month and the supporter plans, where the server has either. */
function Sustained({ instance }: { instance: Instance }) {
  const { locale } = useLocale();
  const t = useStrings();
  const { plans } = useSupporterPlans(instance.supporters_enabled);
  const money = (amount: string, currency: string) =>
    new Intl.NumberFormat(locale, { style: "currency", currency, maximumFractionDigits: 0 }).format(Number(amount));
  return (
    <>
      {instance.funding_meter !== undefined && <FundingMeterView meter={instance.funding_meter} />}
      {plans !== undefined && plans.length > 0 && (
        <PlanList label={t("app.supporters")}>
          {plans.slice(0, 2).map((plan) => (
            <PlanCard
              key={plan.id}
              name={plan.name}
              price={
                <Money
                  amount={money(plan.monthly_price.amount, plan.monthly_price.currency)}
                  per={t("app.landing_sample_month")}
                  size="headline"
                />
              }
              perks={[]}
            />
          ))}
        </PlanList>
      )}
    </>
  );
}

/** The sections the server has, in the order of the story of a visitor deciding whether to join it. */
function useSections(instance: Instance): Section[] {
  const name = instance.name;
  const voice = instance.voice_enabled;
  const events = instance.event_creators === "everyone";
  const sustained = instance.funding_meter !== undefined || instance.supporters_enabled || instance.tips_enabled;
  const sections: (Section | false)[] = [
    {
      key: "posts",
      heading: `Talk with the people of ${name}`,
      lines: ["Post, reply, boost and react with the people here.", "Your home gathers the people you follow."],
      // The way to the real posts, the visitor's own choice to read them, while the server shows them to everyone.
      ...(instance.timelines.local === "everyone" ? { link: "Read the local timeline" } : {}),
      picture: (
        <Picture>
          <SamplePosts domain={instance.domain} />
        </Picture>
      ),
    },
    (voice || events) && {
      key: "together",
      heading: "Talk live, meet up",
      lines: ["People here open voice rooms to talk, and plan events to meet.", "Anyone here can join in."],
      picture: (
        <Picture>
          <Together domain={instance.domain} voice={voice} events={events} />
        </Picture>
      ),
    },
    {
      key: "people",
      heading: "Find your people",
      lines: ["Follow the people here and read them at home.", "Someone runs the server and answers for it."],
      picture: (
        <Picture>
          <SamplePeople domain={instance.domain} />
        </Picture>
      ),
    },
    instance.rules.length > 0 && {
      key: "rules",
      heading: "The rules",
      lines: ["What everyone here agrees to.", "The moderators act on reports against them."],
      link: "About this server",
      picture: (
        <Picture>
          <Rules rules={instance.rules} />
        </Picture>
      ),
    },
    instance.landing_fediverse_explanation && {
      key: "fediverse",
      heading: "Follow anyone in the fediverse",
      lines: [`From ${instance.domain}, follow and reply to people on other servers.`, "They can follow you too."],
      picture: (
        <Picture center>
          <FediverseFigure />
        </Picture>
      ),
    },
    sustained && {
      key: "sustained",
      heading: "Kept running by its people",
      lines: ["Members support the server's costs each month.", "Its books are open to read."],
      link: "See the costs and income",
      picture: (
        <Picture>
          <Sustained instance={instance} />
        </Picture>
      ),
    },
  ];
  return sections.filter((s): s is Section => s !== false);
}

/** The server's head: its banner, its mark and name, with Sign in at the end while it takes new accounts. */
function Head({ instance, signIn = true }: { instance: Instance; signIn?: boolean }) {
  const t = useStrings();
  const server = { ...pageServer(instance, fakeHost), banner: instance.thumbnail?.url };
  const takes = accountOffer(instance.registrations.mode).signUp !== undefined;
  return (
    <>
      {server.banner !== undefined && <img className="lp-banner" src={server.banner} alt="" />}
      <div className="lp-headrow">
        <ServerMark server={server} wordmark={wordmark} size="intro" title />
        {signIn && takes && (
          <LinkButton href={signInPath} kind="secondary">
            {t("app.sign_in_action")}
          </LinkButton>
        )}
      </div>
      {server.description !== undefined && <LandingSummary>{server.description}</LandingSummary>}
    </>
  );
}

/** The server's counts, while it shows them. */
function Counts() {
  const t = useStrings();
  const { locale } = useLocale();
  const counts = useInstanceCounts();
  if (counts === undefined) return null;
  const number = new Intl.NumberFormat(locale);
  const week = counts.daily_posts.reduce((a, b) => a + b, 0);
  return (
    <FigureTiles
      label={t("app.landing_counts")}
      items={[
        { figure: number.format(counts.members), label: t("app.landing_members", { count: counts.members }) },
        { figure: number.format(week), label: t("app.landing_week_posts", { count: week }) },
      ]}
    />
  );
}

/** Joining: the account the registration mode offers, and the line on what it takes; else Sign in. */
function Join({ instance }: { instance: Instance }) {
  const t = useStrings();
  const offer = accountOffer(instance.registrations.mode);
  return (
    <div className="lp-join">
      <LinkButton href={offer.signUp === undefined ? signInPath : signUpPath} kind="primary">
        {t(offer.signUp ?? "app.sign_in_action")}
      </LinkButton>
      {offer.note !== undefined && <FormText muted>{t(offer.note)}</FormText>}
    </div>
  );
}

/** The last section: joining, under its heading. */
function JoinSection({ instance }: { instance: Instance }) {
  return (
    <section className="lp-text">
      <h2>{`Join ${instance.name}`}</h2>
      <p className="lp-muted">Pick a name, and start with the people here.</p>
      <Join instance={instance} />
    </section>
  );
}

function Footer({ instance }: { instance: Instance }) {
  const t = useStrings();
  return (
    <footer className="lp-footer">
      {instance.terms_url !== undefined && <span>{t("app.footer_terms")}</span>}
      {instance.privacy_policy_url !== undefined && <span>{t("app.footer_privacy")}</span>}
      <span>{t("app.landing_source")}</span>
    </footer>
  );
}

/** tour: the introduction and joining, then each section beside its picture, sides alternating, then joining again. */
function Tour({ instance }: { instance: Instance }) {
  const sections = useSections(instance);
  return (
    <div className="lp lp-tour">
      <div className="lp-col">
        <header className="lp-intro">
          <Head instance={instance} />
          <Counts />
          <Join instance={instance} />
        </header>
        {sections.map((s) => (
          <section key={s.key} className="lp-section">
            <Words heading={s.heading} lines={s.lines} link={s.link} />
            {s.picture}
          </section>
        ))}
        <JoinSection instance={instance} />
        <Footer instance={instance} />
      </div>
    </div>
  );
}

/** split: the server and joining in a panel that stays at the start; the tour beside it, each picture at the end. */
function Split({ instance }: { instance: Instance }) {
  const sections = useSections(instance);
  return (
    <div className="lp lp-split">
      <div className="lp-col">
        <header className="lp-panel">
          <Head instance={instance} />
          <Counts />
          <Join instance={instance} />
        </header>
        <div className="lp-tourcol">
          {sections.map((s) => (
            <section key={s.key} className="lp-section">
              <Words heading={s.heading} lines={s.lines} link={s.link} />
              {s.picture}
            </section>
          ))}
          <JoinSection instance={instance} />
          <Footer instance={instance} />
        </div>
      </div>
    </div>
  );
}

/** feed: the introduction beside the server's posts, then the rest of the tour as a grid of pictures over words. */
function Feed({ instance }: { instance: Instance }) {
  const sections = useSections(instance);
  const posts = sections.find((s) => s.key === "posts");
  const rest = sections.filter((s) => s !== posts);
  return (
    <div className="lp lp-feed">
      <div className="lp-col">
        <div className="lp-hero">
          <header className="lp-intro">
            <Head instance={instance} />
            <Counts />
            <Join instance={instance} />
          </header>
          {posts?.picture}
        </div>
        <div className="lp-grid">
          {rest.map((s) => (
            <section key={s.key} className="lp-card">
              {s.picture}
              <Words heading={s.heading} lines={s.lines} link={s.link} />
            </section>
          ))}
        </div>
        <JoinSection instance={instance} />
        <Footer instance={instance} />
      </div>
    </div>
  );
}

/** The options, on the instance once it answered. */
function ServerLanding() {
  const instance = useInstance();
  if (instance === undefined) return null;
  return (
    <>
      <style>{css}</style>
      <Options
        id="server-landing"
        variants={{
          tour: <Tour instance={instance} />,
          split: <Split instance={instance} />,
          feed: <Feed instance={instance} />,
        }}
      />
    </>
  );
}

type Args = { grey?: boolean; server?: Fake["server"] };

/** A server with every section: its posts, rooms and events, people, rules, the fediverse, a meter and plans. */
const full: Fake["server"] = {
  thumbnail: true,
  logo: true,
  registrations: "approval",
  about: { says: "full" },
  supporters: {},
  finance: { costs: "totals", income: "totals", meter: "amounts" },
};

const meta = {
  title: "Landing/Options",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  args: { server: full },
  render: ({ grey = false, server }: Args, { id }) => (
    <VisitorPart key={id} server={server}>
      <div style={grey ? { filter: "grayscale(1)" } : undefined}>
        <ServerLanding />
      </div>
    </VisitorPart>
  ),
} satisfies Meta<Args>;
export default meta;

type Story = StoryObj<typeof meta>;

/** The options in greys only: what is shown, its order and its grouping. */
export const Grey: Story = { args: { grey: true } };
/** The options in the product's colours. */
export const Colour: Story = {};
/** A small server: no rooms, events, supporters or meter, open to anyone; the sections it lacks are left out. */
export const Small: Story = {
  args: { server: { registrations: "open", voiceOff: true, eventCreators: "permitted" } },
};
