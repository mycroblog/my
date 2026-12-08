// SPDX-License-Identifier: AGPL-3.0-only

// The order of the navigation, the screen under the settings' entry Display and posting at
// /settings/display/navigation (ADR-0110 §11): the places the server offers the reader and the divider "From here, in
// the menu" as one list, which the reader orders by hand. The order is kept on this device for the account, and the
// navigation follows each change at once; each change says it was saved in the place of the line about the editor, as
// a setting that saves at once does. Reset to the server's default forgets the order the device keeps, and shows only
// while it keeps one; the focus then goes to the screen's title, as the button is gone.

import { loadNavigationOrder, useNavigationOrder, type AppData } from "@my/app-data";
import { BackButton, Button, NavOrder, Row, SettingsScreen, SettingsSection, useLocale } from "@my/design-system";
import { useRef } from "react";
import { stringsIn } from "../locale";
import { navigationOrderOf, navOrderIds, type NavigationPlaces } from "../nav-order";
import { useSaving } from "./saving";

/** The address of the screen, which a change that could not be said in place leads back to. */
const page = "/settings/display/navigation";

/** What the route's loader reads: the reader's account and the instance, from the cache when it has them. */
export async function loadNavigationOrderScreen(data: AppData): Promise<void> {
  await loadNavigationOrder(data);
}

/** The title of the screen. */
export function useNavigationOrderTitle(): string {
  return stringsIn(useLocale().locale).t("settings.navigation.title");
}

export type NavigationOrderScreenProps = {
  /** Goes back to the entry Display and posting. */
  onBack: () => void;
  /** Every place of the navigation, its glyph and its name as the navigation's item has them. */
  places: NavigationPlaces;
};

/** The screen: the editor of the reader's order, and Reset to the server's default while the device keeps an order. */
export function NavigationOrderScreen({ onBack, places }: NavigationOrderScreenProps) {
  const { t } = stringsIn(useLocale().locale);
  const { order, kept, keep, forget } = useNavigationOrder(true);
  const title = t("settings.navigation.title");
  const { state, save } = useSaving(title, page);
  const titleRef = useRef<HTMLHeadingElement>(null);
  return (
    <SettingsScreen
      sub
      title={title}
      titleRef={titleRef}
      back={<BackButton onPress={onBack}>{t("settings.entry.display")}</BackButton>}
    >
      <SettingsSection heading={t("settings.navigation.section")} about={t("settings.navigation.section.about")}>
        <NavOrder
          label={title}
          about={t("settings.navigation.about")}
          places={places}
          order={navOrderIds(order)}
          onChange={(ids) => {
            save(() => {
              keep(navigationOrderOf(ids, places));
              return Promise.resolve();
            });
          }}
          save={state}
        />
        {kept && (
          <Row justify="start">
            <Button
              size="timeline"
              touch
              onPress={() => {
                save(() => {
                  forget();
                  return Promise.resolve();
                });
                titleRef.current?.focus();
              }}
            >
              {t("settings.navigation.reset")}
            </Button>
          </Row>
        )}
      </SettingsSection>
    </SettingsScreen>
  );
}
