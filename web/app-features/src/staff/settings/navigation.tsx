// SPDX-License-Identifier: AGPL-3.0-only

// The server's default order of the navigation as a field of the general settings' form (ADR-0110 §11): the setting
// `navigation_order` in the editor a reader orders their own with, every place there is, offered by the server or not,
// so that a place turned on later already has its place. A place the setting lacks stands at the end of the menu. The
// form saves it with the rest, so the editor has no save state of its own; Reset to the built-in order puts the order
// the server starts with into the field, which the form then saves as any change.

import {
  builtInNavigationOrder,
  navigationPlaces,
  parseNavigationOrder,
  serializeNavigationOrder,
  type NavigationOrder,
} from "@my/app-data";
import { Button, FieldError, NavOrder, Row, Stack } from "@my/design-system";
import type { ReactNode } from "react";
import { navigationOrderOf, navOrderIds, type NavigationPlaces } from "../../nav-order";
import { useStaffStrings } from "../parts";

/** The order `value` writes, the built-in one for none, with every place it lacks at the end of the menu. */
function orderOf(value: string): NavigationOrder {
  const order = parseNavigationOrder(value) ?? builtInNavigationOrder;
  const has = new Set([...order.bar, ...order.menu]);
  return { bar: order.bar, menu: [...order.menu, ...navigationPlaces.filter((p) => !has.has(p))] };
}

/** The field of the default order: the editor, the field's error under it, and Reset to the built-in order. */
export function NavigationField({
  id,
  places,
  value,
  error,
  onChange,
}: {
  /** Names the field's error, `<id>-error`. */
  id: string;
  /** Every place of the navigation, as the navigation names it. */
  places: NavigationPlaces;
  /** The setting's value, as the server writes it. */
  value: string;
  error?: string | undefined;
  onChange: (value: string) => void;
}): ReactNode {
  const { t } = useStaffStrings();
  return (
    <Stack gap="screen-row-gap">
      <NavOrder
        label={t("staff_settings.navigation.label")}
        about={t("staff_settings.navigation.about")}
        places={places}
        order={navOrderIds(orderOf(value))}
        onChange={(ids) => {
          onChange(serializeNavigationOrder(navigationOrderOf(ids, places)));
        }}
        save={null}
      />
      {error !== undefined && <FieldError id={`${id}-error`}>{error}</FieldError>}
      <Row justify="start">
        <Button
          size="timeline"
          touch
          onPress={() => {
            onChange(serializeNavigationOrder(builtInNavigationOrder));
          }}
        >
          {t("staff_settings.navigation.reset")}
        </Button>
      </Row>
    </Stack>
  );
}
