// SPDX-License-Identifier: AGPL-3.0-only

// The scenes of the landing page's tour: beside each section's words, the app's own parts at their own size, drawing
// the sample content (landing-samples.tsx), never a member's. What the operator published stands as it is: the
// server's rules and its contact, its funding meter, its supporter plans and the amounts of a tip. The page shows
// every scene hidden from assistive technology and from the pointer.

import {
  AccountLine,
  Post,
  useEventWhen,
  useGoingCount,
  useHeadcount,
  useNeighborsName,
  type PostReaction,
} from "@my/app-components";
import type { Instance, Money as Amount, SupporterPlan } from "@my/app-data";
import { FundingMeterView, useMoney, useSampleWords } from "@my/app-features";
import {
  AnswerChoice,
  Avatar,
  dateFormat,
  Faces,
  FediverseFigure,
  instantAt,
  Money,
  ParticipantGrid,
  ParticipantTile,
  PlaceLine,
  PlaceList,
  RoomControl,
  RoomControls,
  RoomTitle,
  Row,
  SceneBubbles,
  SceneCard,
  SceneDate,
  SceneFace,
  SceneFloat,
  SceneHead,
  SceneLine,
  SceneMenu,
  ScenePhone,
  ScenePlans,
  SceneRules,
  SceneStack,
  timeZoneName,
  useLocale,
  useTimeZone,
  wallTime,
  type SceneReaction,
} from "@my/design-system";
import { useStrings } from "../locale";
import {
  day,
  faceOf,
  hour,
  minute,
  sampleEmoji,
  sampleName,
  samplePeople,
  samplePhoto,
  samplePost,
  type SampleFace,
  type SampleLocal,
} from "./landing-samples";

/** The reactions with the sample of the server's own emoji, which a server without custom emoji does not show. */
export function sparkles(count: number, custom: boolean): PostReaction {
  return custom ? { name: "sparkle", shortcode: "sparkle", emoji: sampleEmoji(), count } : { name: "✨", count };
}

/** A made-up person's face. */
function Face({
  who,
  size = "row",
  reaction,
}: {
  who: SampleFace;
  size?: "row" | "post";
  reaction?: SceneReaction | undefined;
}) {
  return <SceneFace name={who} src={faceOf(who)} size={size} reaction={reaction} />;
}

/** A glimpse of the place, where the server has no picture of its own: people talking. */
export function Glimpse({ custom }: { custom: boolean }) {
  const t = useStrings();
  const { locale } = useLocale();
  const people = samplePeople();
  const now = Date.now();
  const loaf = samplePost("loaf", people.sam, t("app.landing_sample_loaf"), locale, now - 40 * minute, {
    replies_count: 3,
    favourites_count: 9,
    reactions: [{ name: "😋", count: 4 }, sparkles(2, custom)],
  });
  const reply = samplePost("loaf-reply", people.hana, t("app.landing_sample_loaf_reply"), locale, now - 22 * minute);
  const moon = samplePost("moon", people.mio, t("app.landing_sample_moon"), locale, now - 6 * minute);
  return (
    <>
      <SceneCard>
        <Post status={loaf} />
      </SceneCard>
      <SceneFloat>
        <Post status={reply} review />
      </SceneFloat>
      <SceneFloat back>
        <Post status={moon} review />
      </SceneFloat>
    </>
  );
}

/** Posts: a photo with reactions under it, the server's own emoji among them where it has any, and a reply coming in. */
export function TalkScene({ custom }: { custom: boolean }) {
  const t = useStrings();
  const { locale } = useLocale();
  const people = samplePeople();
  const now = Date.now();
  const photo = samplePhoto();
  const ridge = samplePost("ridge", people.yuki, t("app.landing_sample_ridge"), locale, now - 25 * minute, {
    media_attachments: [
      {
        id: "sample-ridge-photo",
        type: "image",
        url: photo.url,
        preview_url: photo.url,
        description: t("app.landing_sample_ridge_photo"),
        meta: { width: photo.width, height: photo.height },
      },
    ],
    replies_count: 4,
    boosts_count: 2,
    favourites_count: 11,
    reactions: [sparkles(6, custom), { name: "🎉", count: 3 }],
  });
  const reply = samplePost("ridge-reply", people.sam, t("app.landing_sample_ridge_reply"), locale, now - 12 * minute);
  return (
    <SceneStack>
      <SceneCard>
        <Post status={ridge} />
      </SceneCard>
      <SceneFloat>
        <Post status={reply} review />
      </SceneFloat>
    </SceneStack>
  );
}

/** A voice chat room: who speaks, who listens, and the way in. */
export function VoiceScene() {
  const t = useStrings();
  const words = useSampleWords().room;
  const count = useHeadcount(7);
  const tile = (
    who: SampleLocal,
    size: "stage" | "listener",
    more: { role?: string; speaking?: string; hand?: string },
  ) => <ParticipantTile key={who} name={sampleName(who)} src={faceOf(who)} size={size} {...more} />;
  return (
    <SceneStack>
      <SceneCard>
        <RoomTitle icon="📻" name={t("app.landing_sample_room")} count={count} />
        <ParticipantGrid label={words.speakers} size="stage">
          {tile("hana", "stage", { role: words.host, speaking: words.speaking })}
          {tile("sam", "stage", {})}
          {tile("layla", "stage", {})}
        </ParticipantGrid>
        <ParticipantGrid label={words.listeners} size="listener">
          {tile("marco", "listener", { hand: words.hand })}
          {tile("ren", "listener", {})}
          {tile("mio", "listener", {})}
          {tile("yuki", "listener", {})}
        </ParticipantGrid>
        <RoomControls label={words.controls} end={<RoomControl icon="leave" label={words.leave} />}>
          <RoomControl icon="hand" label={words.raiseHand} />
          <RoomControl icon="react" label={words.react} />
        </RoomControls>
      </SceneCard>
      <SceneBubbles emoji={["👏", "😂", "🎉"]} />
    </SceneStack>
  );
}

/** An event: when and where, the answer, who goes, and a word on its board. */
export function EventScene() {
  const t = useStrings();
  const { locale } = useLocale();
  const timeZone = useTimeZone();
  const words = useSampleWords().event;
  const people = samplePeople();
  const now = Date.now();
  // In three days, from nine to eleven in the morning of the reader's zone.
  const starts = instantAt({ ...wallTime(new Date(now + 3 * day), timeZone), hour: 9, minute: 0 }, timeZone);
  const when = useEventWhen({
    starts_at: starts.toISOString(),
    ends_at: new Date(starts.getTime() + 2 * hour).toISOString(),
    time_zone: timeZoneName(timeZone),
  });
  const going = useGoingCount(12, false);
  const board = samplePost("board", people.mio, t("app.landing_sample_event_board"), locale, now - 3 * hour);
  return (
    <SceneStack>
      <SceneCard>
        <SceneDate
          month={dateFormat(locale, timeZone, { month: "short" }).format(starts)}
          day={new Intl.NumberFormat(locale).format(wallTime(starts, timeZone).day)}
        />
        <SceneHead label={when.shown} title={t("app.landing_sample_event")} />
        <PlaceList label={words.where}>
          <PlaceLine kind="physical" label={words.inPerson} name={t("app.landing_sample_event_place")} />
          <PlaceLine kind="voice" label={words.voiceRoom} note={words.roomOpens} />
        </PlaceList>
        <AnswerChoice label={words.yourAnswer} names={words.answers} value="yes" onChange={() => undefined} />
        <SceneLine
          start={
            <Faces>
              {(["ren", "hana", "sam", "mio"] as const).map((who) => (
                <Avatar key={who} name={sampleName(who)} src={faceOf(who)} size="row" decorative />
              ))}
            </Faces>
          }
        >
          {going.label}
        </SceneLine>
      </SceneCard>
      <SceneFloat>
        <Post status={board} review />
      </SceneFloat>
    </SceneStack>
  );
}

/** The fediverse: this server's place and its people, the roads, and the places they lead to. */
export function FediverseScene({ domain, custom }: { domain: string; custom: boolean }) {
  const t = useStrings();
  const neighbors = useNeighborsName();
  return (
    <FediverseFigure
      name={domain}
      crowd={[
        <Face key="hana" who="hana" size="post" />,
        <Face key="yuki" who="yuki" size="post" reaction={custom ? { src: sampleEmoji().url } : { emoji: "✨" }} />,
        <Face key="sam" who="sam" size="post" />,
        <Face key="layla" who="layla" size="post" reaction={{ emoji: "🎉" }} />,
        <Face key="ren" who="ren" size="post" />,
        <Face key="mio" who="mio" size="post" />,
      ]}
      neighbors={{ label: neighbors, face: <Face who="hana" />, text: t("app.landing_sample_neighbors") }}
      sent={{ face: <Face who="sam" />, text: t("app.landing_sample_question") }}
      answered={{ face: <Face who="far2" />, text: t("app.landing_sample_answer") }}
      follow={{ from: <Face who="far3" />, to: <Face who="yuki" /> }}
      others={[
        { name: "Mastodon", faces: [<Face key="a" who="far1" />, <Face key="b" who="far2" />] },
        { name: "Misskey", faces: [<Face key="a" who="far3" />, <Face key="b" who="far4" />] },
        { name: "GoToSocial", faces: [<Face key="a" who="far4" />, <Face key="b" who="far1" />] },
      ]}
    />
  );
}

/** The phone: the app at home on it, and a notification coming in. */
export function PhoneScene() {
  const t = useStrings();
  const { locale } = useLocale();
  const words = useSampleWords();
  const people = samplePeople();
  const now = Date.now();
  const tea = samplePost("tea", people.layla, t("app.landing_sample_tea"), locale, now - 8 * minute, {
    replies_count: 2,
    favourites_count: 5,
    reactions: [{ name: "🍵", count: 3 }],
  });
  const river = samplePost("river", people.ren, t("app.landing_sample_river"), locale, now - 31 * minute, {
    favourites_count: 4,
  });
  const moon = samplePost("phone-moon", people.mio, t("app.landing_sample_moon"), locale, now - 52 * minute, {
    replies_count: 1,
    favourites_count: 7,
  });
  return (
    <ScenePhone
      posts={[<Post key="tea" status={tea} />, <Post key="river" status={river} />, <Post key="moon" status={moon} />]}
      toast={{
        face: <Face who="hana" size="post" />,
        title: words.mentioned(sampleName("hana")),
        text: t("app.landing_sample_push"),
      }}
    />
  );
}

/** The most rules a scene shows: the first of them, which the about page shows in full. */
const shownRules = 5;

/**
 * Who looks after the place, and what a member can do about what they would rather not see: the server's own rules,
 * a made-up post with its menu open under it (mute, block, report), and the contact the server names. Without rules
 * the post is the scene's card.
 */
export function RulesScene({ instance }: { instance: Instance }) {
  const t = useStrings();
  const { locale } = useLocale();
  const words = useSampleWords().menu;
  const number = new Intl.NumberFormat(locale);
  const rules = instance.rules.slice(0, shownRules);
  const contact = instance.contact?.account;
  const loud = samplePost("match", samplePeople().theo, t("app.landing_sample_match"), locale, Date.now() - 3 * minute);
  const menu = (
    <SceneMenu
      items={[
        { icon: "mute", label: words.mute },
        { icon: "block", label: words.block },
        { icon: "report", label: words.report },
      ]}
    />
  );
  return (
    <SceneStack>
      {rules.length > 0 && (
        <SceneCard>
          <SceneRules rules={rules.map((rule) => rule.text)} numbers={rules.map((_, i) => number.format(i + 1))} />
        </SceneCard>
      )}
      {rules.length > 0 ? (
        <SceneFloat>
          <Post status={loud} />
          {menu}
        </SceneFloat>
      ) : (
        <SceneCard>
          <Post status={loud} />
          {menu}
        </SceneCard>
      )}
      {contact !== undefined && (
        <SceneFloat back label={t("app.landing_contact")}>
          <AccountLine account={contact} />
        </SceneFloat>
      )}
    </SceneStack>
  );
}

const shownPlans = 3;

/**
 * How the server is paid for: this month's meter where it publishes one, and its plans; on a server that takes tips
 * and has no plan, the amounts of a tip.
 */
export function SustainScene({
  meter,
  plans,
  amounts,
}: {
  meter: Instance["funding_meter"];
  plans: readonly SupporterPlan[];
  amounts: readonly Amount[];
}) {
  const t = useStrings();
  const money = useMoney();
  return (
    <SceneStack>
      {meter !== undefined && (
        <SceneCard>
          <FundingMeterView meter={meter} />
        </SceneCard>
      )}
      {plans.length > 0 ? (
        <ScenePlans
          plans={plans.slice(0, shownPlans).map((plan) => ({
            key: plan.id,
            name: plan.name,
            description: plan.description,
            price: <Money amount={money(plan.monthly_price)} per={t("app.landing_sample_month")} size="headline" />,
          }))}
        />
      ) : (
        amounts.length > 0 && (
          <SceneCard>
            <Row wrap gap="entry-room">
              {amounts.map((amount) => (
                <Money key={amount.amount} amount={money(amount)} size="headline" />
              ))}
            </Row>
          </SceneCard>
        )
      )}
    </SceneStack>
  );
}
