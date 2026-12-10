// SPDX-License-Identifier: AGPL-3.0-only

// The tiles of what else a member can do, which the landing pages share: a server's own page shows those of what it
// has on (landing.tsx), and a tour of the product every one (tour-scenes.tsx). Each is a sample of its screen
// (landing-samples.tsx) over its name and its sentence.

import { LandingTiles } from "@my/design-system";
import { useStrings } from "../locale";
import type { MessageId } from "../messages.gen";
import { useLandingSamples } from "./landing-samples";

/** A thing a member can do on a server, which a tile of a landing page shows: its name and its sentence. */
export type Feature = { readonly key: string; readonly name: MessageId; readonly text: MessageId };

/**
 * Every thing a tile shows, in the tiles' order: what every server has (polls, content warnings, quotes), then what
 * not every server of the fediverse offers.
 */
export const everyFeature = [
  { key: "polls", name: "app.landing_feature_polls_name", text: "app.landing_feature_polls" },
  { key: "cw", name: "app.landing_feature_cw_name", text: "app.landing_feature_cw" },
  { key: "quotes", name: "app.landing_feature_quotes_name", text: "app.landing_feature_quotes" },
  { key: "articles", name: "app.landing_feature_articles_name", text: "app.landing_feature_articles" },
  { key: "search", name: "app.search", text: "app.landing_feature_search" },
  { key: "translation", name: "app.landing_feature_translation_name", text: "app.landing_feature_translation" },
] as const satisfies readonly Feature[];

/** The tiles of `features` under `heading`: for each, a sample of its screen over its name and its sentence. */
export function FeatureTiles({ heading, features }: { heading: string; features: readonly Feature[] }) {
  const t = useStrings();
  const samples = useLandingSamples();
  return (
    <LandingTiles
      heading={heading}
      items={features.map((f) => ({ key: f.key, name: t(f.name), text: t(f.text), sample: samples[f.key] }))}
    />
  );
}
