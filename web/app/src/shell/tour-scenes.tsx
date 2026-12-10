// SPDX-License-Identifier: AGPL-3.0-only

// The scenes of a tour of the product for someone who might run a server (the documentation site's landing page,
// which draws them through scenes.ts), beside the scenes a server's own page has (landing-scenes.tsx): what the
// moderators see, the supporters' page, the open books, the settings a server runs on, and a bot of the client
// library; the product at a glance, for the tour's hero; and the tiles of everything else a member can do. Like
// those, each is the app's own parts at their own size over sample content (landing-samples.tsx), and none reads a
// server.

import {
  AccountLine,
  EventListLine,
  Post,
  reportPath,
  sentenceHandleOf,
  VoiceRoomLine,
  type EventShown,
  type PostAccount,
  type RoomShown,
} from "@my/app-components";
import {
  financePeriodAfter,
  type CostPeriodTotal,
  type FundingMeter,
  type Money as Amount,
  type reportCategories,
} from "@my/app-data";
import { FundingMeterView, PeriodStatement, useMoney, useSampleWords } from "@my/app-features";
import {
  Badge,
  Button,
  GroupHeading,
  instantAt,
  LogEntry,
  LogList,
  Money,
  type RecordColumn,
  type RecordRow,
  RecordTable,
  RelativeTime,
  Row,
  RowItem,
  RowList,
  SceneCard,
  SceneCode,
  SceneFloat,
  SceneMenu,
  ScenePlans,
  SceneStack,
  SentenceName,
  Stack,
  StateMark,
  timeZoneName,
  useLocale,
  useTimeZone,
  wallTime,
} from "@my/design-system";
import { useStrings } from "../locale";
import { day, hour, mentioning, minute, samplePeople, samplePost, sampleStranger } from "./landing-samples";
import { sparkles } from "./landing-scenes";
import { everyFeature, FeatureTiles } from "./landing-tiles";

type ReportColumn = "category" | "filed" | "state";

/**
 * Moderation: the queue of reports as the moderators share it, the newest the reader's; the account that report is
 * about, with Resolve and its menu open; and the audit log's entry of a report another moderator resolved.
 */
export function ModerationScene() {
  const t = useStrings();
  const { locale } = useLocale();
  const words = useSampleWords().reports;
  const people = samplePeople();
  const now = Date.now();
  // An account of another server that advertises, which members reported.
  const seller = sampleStranger("quickdeals", "Quick Deals", "far1");
  const reported = samplePost("match", people.theo, t("app.landing_sample_match"), locale, now - 14 * minute);
  const columns: RecordColumn<ReportColumn>[] = [
    { key: "category", label: words.columns.category, bare: true },
    { key: "filed", label: words.columns.filed, kind: "fit", bare: true },
    { key: "state", label: words.columns.state, kind: "fit", beside: true },
  ];
  const report = (
    id: string,
    about: PostAccount,
    by: PostAccount,
    category: (typeof reportCategories)[number],
    filed: number,
    mine = false,
  ): RecordRow<ReportColumn> => ({
    id,
    head: sentenceHandleOf(about),
    caption: words.by(sentenceHandleOf(by)),
    href: reportPath(id),
    cells: {
      category: words.category(category),
      filed: <RelativeTime date={new Date(filed)} />,
      state: <StateMark state={mine ? "assigned" : "open"}>{mine ? words.assignedYou : words.open}</StateMark>,
    },
  });
  return (
    <SceneStack>
      <SceneCard label={words.table}>
        <RecordTable
          label={words.table}
          head={{ label: words.columns.account }}
          columns={columns}
          rows={[
            report("sample-report-3", people.theo, people.layla, "violation", now - 12 * minute, true),
            report("sample-report-2", seller, people.ren, "spam", now - 26 * minute),
            report("sample-report-1", seller, people.mio, "spam", now - 2 * hour),
          ]}
        />
      </SceneCard>
      <SceneFloat>
        {/* The post the report is about, and what the report's screen offers the reader who handles it: to hand it
            back, and to resolve it. */}
        <Post status={reported} review />
        <Row justify="end" gap="chip-spacing">
          <Button size="timeline">{words.unassign}</Button>
          <Button kind="primary" size="timeline">
            {words.resolve}
          </Button>
        </Row>
        <SceneMenu
          items={[
            { icon: "moderation", label: words.actioned },
            { icon: "stateResolved", label: words.dismissed },
          ]}
        />
      </SceneFloat>
      <SceneFloat back label={words.auditLog}>
        <LogList label={words.auditLog}>
          <LogEntry icon="report" date={new Date(now - 11 * minute)}>
            {words.assigned({
              actor: <SentenceName>{sentenceHandleOf(people.hana)}</SentenceName>,
              target: <SentenceName>{sentenceHandleOf(people.theo)}</SentenceName>,
            })}
          </LogEntry>
        </LogList>
      </SceneFloat>
    </SceneStack>
  );
}

/** An amount of the samples, in yen. */
const yen = (amount: number): Amount => ({ amount: String(amount), currency: "JPY" });

/**
 * Supporters: two sample plans with what each costs a month, and the supporters who chose to be listed, under their
 * plans as the supporters' page lists them.
 */
export function SupportersScene() {
  const t = useStrings();
  const words = useSampleWords().supporters;
  const money = useMoney();
  const people = samplePeople();
  const plans = [
    {
      key: "coffee",
      name: t("app.landing_sample_plan_coffee"),
      description: t("app.landing_sample_plan_coffee_text"),
      price: yen(500),
      supporter: people.marco,
    },
    {
      key: "loaf",
      name: t("app.landing_sample_plan_loaf"),
      description: t("app.landing_sample_plan_loaf_text"),
      price: yen(1500),
      supporter: people.layla,
    },
  ];
  return (
    <SceneStack>
      <ScenePlans
        label={words.plans}
        plans={plans.map((plan) => ({
          key: plan.key,
          name: plan.name,
          description: plan.description,
          price: <Money amount={money(plan.price)} per={t("app.landing_sample_month")} size="headline" />,
        }))}
      />
      <SceneFloat label={words.list}>
        <Stack gap="entry-room">
          {plans.map((plan) => (
            <Stack key={plan.key} gap="entry-line">
              <GroupHeading>{plan.name}</GroupHeading>
              <RowList label={plan.name}>
                <RowItem>
                  <AccountLine account={plan.supporter} />
                </RowItem>
              </RowList>
            </Stack>
          ))}
        </Stack>
      </SceneFloat>
    </SceneStack>
  );
}

/** What the sample server took in this month, in yen, and what it cost, by what each cost is for and who billed it. */
const books = {
  income: 1796,
  costs: [
    { category: "compute", provider: "cloud.example", amount: 1800 },
    { category: "storage", provider: "cloud.example", amount: 343 },
    { category: "domain", provider: "names.example", amount: 180 },
  ],
} as const;

/**
 * Open books: this month's funding meter with its amounts, and the month's statement (its income, its costs by what
 * each is for, and the balance), as the page of a server's costs and income shows them. The month is today's.
 */
export function BooksScene() {
  const { locale } = useLocale();
  // The month that holds today in UTC, as the server's meter counts it.
  const period = financePeriodAfter("month", new Date().toISOString().slice(0, 10), 0);
  if (period === undefined) return null;
  const dates = { label: period.label, starts_on: period.startsOn, ends_on: period.endsOn };
  const costs = books.costs.reduce((sum, line) => sum + line.amount, 0);
  const cost: CostPeriodTotal = {
    ...dates,
    totals: [yen(costs)],
    breakdown: books.costs.map((line) => ({ ...line, amount: yen(line.amount) })),
    estimated: false,
  };
  const meter: FundingMeter = {
    ...dates,
    visibility: "amounts",
    percent: Math.floor((100 * books.income) / costs),
    covered: books.income >= costs,
    estimated: false,
    rail: false,
    income: yen(books.income),
    target: yen(costs),
    target_is_costs: true,
  };
  const month = new Intl.DateTimeFormat(locale, { year: "numeric", month: "long", timeZone: "UTC" }).format(
    new Date(`${period.startsOn}T00:00:00Z`),
  );
  return (
    <SceneStack>
      <SceneCard>
        <FundingMeterView meter={meter} detail />
      </SceneCard>
      <SceneFloat label={month}>
        <PeriodStatement
          label={month}
          cost={cost}
          got={{ net: [yen(books.income)], balance: [yen(books.income - costs)] }}
          sources={undefined}
          converted={undefined}
        />
      </SceneFloat>
    </SceneStack>
  );
}

/** What a server on one machine is given, and the commands that start it (docs/reference/configuration.md, cli.md). */
const oneMachine = [
  "MY_HOST=mycroblog.example",
  "MY_DATABASE_URL=/var/lib/my/my.db",
  "MY_KEK_FILE=/etc/my/kek",
  "$ my schema apply && my db upgrade",
  "$ my serve",
].join("\n");

/** The settings that move it to PostgreSQL, media in a bucket, and a web process apart from its workers. */
const grown = ["MY_DATABASE=postgres", "MY_BLOB=s3", "MY_STREAM=postgres", "MY_ROLE=web"].join("\n");

/** Running a server: the settings and commands of one machine, and the settings that change as it grows. */
/**
 * What runs under a block of settings, as the settings name it: each process by its `role`, then where the data is
 * kept, by the values of `database` and `blob`. Never translated.
 */
const running = (roles: readonly string[], stores: readonly string[]) => (
  <Row wrap gap="chip-spacing">
    {roles.map((role, i) => (
      <Badge key={`${role}-${String(i)}`} hue="teal">
        {role}
      </Badge>
    ))}
    {stores.map((store) => (
      <Badge key={store} hue="orange">
        {store}
      </Badge>
    ))}
  </Row>
);

export function ScaleScene() {
  const t = useStrings();
  return (
    <SceneStack>
      <SceneCard label={t("app.landing_sample_scale_one")}>
        <SceneCode code={oneMachine} />
        {running(["all"], ["sqlite", "fs"])}
      </SceneCard>
      <SceneFloat label={t("app.landing_sample_scale_grown")}>
        <SceneCode code={grown} />
        {running(["web", "web", "worker"], ["postgres", "s3"])}
      </SceneFloat>
    </SceneStack>
  );
}

/** The echo bot of the client library for TypeScript (pkg/mybot/ts), which answers a mention with its text. */
const echoBot = `import { Bot } from "@mycroblog/mybot";

const env = process.env;
const bot = new Bot({
  server: env.SERVER_URL!,
  oauth: {
    clientId: env.APP_ID!,
    clientSecret: env.APP_SECRET!,
  },
  refreshToken: env.REFRESH_TOKEN!,
  userAgent: "echobot/1.0",
});
bot.onMention(async (ctx) => {
  await ctx.reply(ctx.text);
});
await bot.run();`;

/**
 * Extending a server: the source of a bot, and what it does, a member's post that mentions it and its reply, which
 * mentions the member before the text it was sent, as the library's replies do.
 */
export function ExtendScene() {
  const t = useStrings();
  const { locale } = useLocale();
  const people = samplePeople();
  const now = Date.now();
  const question = t("app.landing_sample_bot_question");
  const asked = mentioning([people.echo], question);
  const ask = samplePost("bot-ask", people.sam, question, locale, now - 2 * minute, { ...asked, replies_count: 1 });
  const answer = samplePost("bot-answer", people.echo, question, locale, now - minute, {
    ...mentioning([people.sam, people.echo], question),
    in_reply_to_account_id: people.sam.id,
  });
  return (
    <SceneStack>
      <SceneCard>
        <SceneCode code={echoBot} />
      </SceneCard>
      <SceneFloat>
        <Post status={ask} review />
      </SceneFloat>
      <SceneFloat back>
        <Post status={answer} review />
      </SceneFloat>
    </SceneStack>
  );
}

/**
 * The product at a glance, for the hero of the tour, where a server's own page has its glimpse of posts: a post with
 * its reactions and a reply, a voice chat room going on, and an event to come, each as its list shows it.
 */
export function ProductGlimpse() {
  const t = useStrings();
  const { locale } = useLocale();
  const timeZone = useTimeZone();
  const people = samplePeople();
  const now = Date.now();
  const loaf = samplePost("loaf", people.sam, t("app.landing_sample_loaf"), locale, now - 40 * minute, {
    replies_count: 3,
    favourites_count: 9,
    reactions: [{ name: "😋", count: 4 }, sparkles(2, true)],
  });
  const reply = samplePost("loaf-reply", people.hana, t("app.landing_sample_loaf_reply"), locale, now - 22 * minute);
  const speaker = (account: PostAccount, hosting = false) => ({ account, role: "speaker" as const, hosting });
  const room: RoomShown = {
    id: "sample-room",
    name: t("app.landing_sample_room"),
    icon: { name: "📻" },
    host: people.hana,
    participants_count: 7,
    participants: [speaker(people.hana, true), speaker(people.sam), speaker(people.layla)],
  };
  // In three days, from nine to eleven in the morning of the reader's zone.
  const starts = instantAt({ ...wallTime(new Date(now + 3 * day), timeZone), hour: 9, minute: 0 }, timeZone);
  const event: EventShown = {
    id: "sample-event",
    title: t("app.landing_sample_event"),
    organizer: people.ren,
    time_zone: timeZoneName(timeZone),
    starts_at: starts.toISOString(),
    ends_at: new Date(starts.getTime() + 2 * hour).toISOString(),
    state: "scheduled",
    places: [{ kind: "physical" }],
    hidden_places: [],
    going_count: 12,
  };
  return (
    <>
      <SceneCard>
        <Post status={loaf} />
        <Post status={reply} review />
      </SceneCard>
      <SceneFloat>
        <VoiceRoomLine room={room} />
      </SceneFloat>
      <SceneFloat back>
        <EventListLine event={event} now={now} />
      </SceneFloat>
    </>
  );
}

/** What a member can do on a server as it starts: the search of posts and translation wait for what the operator connects. */
const fromTheStart = everyFeature.filter((feature) => feature.key !== "search" && feature.key !== "translation");

/** The tiles of what else a member can do on every server, under the `heading`. */
export function TourTiles({ heading }: { heading: string }) {
  return <FeatureTiles heading={heading} features={fromTheStart} />;
}
