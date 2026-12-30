// SPDX-License-Identifier: AGPL-3.0-only

// Keyboard shortcuts, the entry of the settings at /settings/shortcuts: whether the shortcuts that are characters alone
// act (WCAG 2.1.4), and which key each action has, both kept on this device alone and applied at once (@my/platform's
// character-keys.ts and shortcut-keys.ts). The list of the shortcuts holds the same switch, for a reader without an
// account. A key is typed in a field, one character or two for a sequence, so that an input method, speech and a
// screen reader's own keys do not stand in the way; a key another action has is refused, by that action's name. An
// action whose default the reader gave to another says so in its row (key-choices.ts of @my/design-system).

import {
  applyChoices,
  Button,
  choicesText,
  ConfirmDialog,
  holderOfKeys,
  ModalPresence,
  parseChoices,
  readKeys,
  Row,
  SettingsList,
  SettingsListRow,
  SettingsScreen,
  SettingsSection,
  ShortcutKeys,
  Stack,
  TextField,
  typedKeys,
  useLocale,
  withChoice,
  type KeyChoices,
} from "@my/design-system";
import {
  keepCharacterKeys,
  keepShortcutKeys,
  namesCommandKey,
  readCharacterKeys,
  readShortcutKeys,
  watchCharacterKeys,
  watchShortcutKeys,
} from "@my/platform";
import { useId, useState, useSyncExternalStore } from "react";
import { stringsIn } from "../locale";
import { Toggle } from "./controls";
import type { SettingsEntryProps, ShortcutActions } from "./entries";

type T = ReturnType<typeof stringsIn>["t"];

const page = "/settings/shortcuts";

const keep = (choices: KeyChoices) => {
  keepShortcutKeys(choicesText(choices));
};

/** The dialog that changes the key of the action `id`: the field of its keys, which left empty takes the key away, and the default again. */
function KeyDialog({
  id,
  actions: { keymap, names },
  choices,
  onClose,
  t,
}: {
  id: string;
  actions: ShortcutActions;
  choices: KeyChoices;
  onClose: () => void;
  t: T;
}) {
  const fieldId = useId();
  const binding = keymap[id];
  const state = applyChoices(keymap, choices).states.get(id);
  const now = state?.lost?.keys ?? state?.keys.find((k) => readKeys(typedKeys(k), "screen") === k) ?? "";
  const [text, setText] = useState(typedKeys(now));
  const [error, setError] = useState<string | undefined>(undefined);
  if (binding === undefined) return null;
  const sequence = binding.scope === "screen" ? "yes" : "no";
  const save = () => {
    const keys = readKeys(text, binding.scope);
    if (typeof keys === "object" && keys !== null) {
      setError(t("settings.shortcuts.refused", { why: keys.refused === "character" ? "character" : sequence }));
      return;
    }
    const holder = keys === null ? undefined : holderOfKeys(keymap, choices, id, keys);
    if (keys !== null && holder !== undefined) {
      setError(t("settings.shortcuts.taken", { key: typedKeys(keys), action: names[holder] ?? holder }));
      return;
    }
    // The default, typed, is the default.
    keep(withChoice(choices, id, keys !== null && binding.keys.includes(keys) ? undefined : keys));
    onClose();
  };
  return (
    <ConfirmDialog
      title={t("settings.shortcuts.change_title", { action: names[id] ?? id })}
      cancel={t("settings.shortcuts.cancel")}
      confirm={t("settings.shortcuts.save")}
      onCancel={onClose}
      onConfirm={save}
      field={
        <Stack gap="dialog-row">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              save();
            }}
          >
            <TextField
              id={fieldId}
              name="keys"
              label={t("settings.shortcuts.field")}
              defaultValue={text}
              autoComplete="off"
              autoCapitalize="none"
              autoFocus
              error={error}
              onChange={(value) => {
                setText(value);
                setError(undefined);
              }}
            />
          </form>

          {state?.chosen === true && (
            <Row justify="start">
              <Button
                size="target"
                onPress={() => {
                  keep(withChoice(choices, id, undefined));
                  onClose();
                }}
              >
                {t("settings.shortcuts.reset")}
              </Button>
            </Row>
          )}
        </Stack>
      }
    >
      {t("settings.shortcuts.change_about", { sequence })}
    </ConfirmDialog>
  );
}

/** Every action with its keys, in groups, each with the button that changes it, and the way back to every default. */
function Keys({ actions, t }: { actions: ShortcutActions; t: T }) {
  const choices = parseChoices(useSyncExternalStore(watchShortcutKeys, readShortcutKeys, () => null));
  const { states } = applyChoices(actions.keymap, choices);
  const { names } = actions;
  const mac = namesCommandKey();
  const [changing, setChanging] = useState<string | null>(null);
  const [resetting, setResetting] = useState(false);
  return (
    <>
      <SettingsSection heading={t("settings.shortcuts.assigned")} about={t("settings.shortcuts.assigned.about")}>
        <Row justify="start">
          <Button
            size="target"
            onPress={() => {
              setResetting(true);
            }}
          >
            {t("settings.shortcuts.reset_all")}
          </Button>
        </Row>
      </SettingsSection>
      {actions.groups.map(({ heading, names: own }) => (
        <SettingsSection key={heading} heading={heading}>
          <SettingsList label={heading}>
            {Object.entries(own).map(([id, name]) => {
              const state = states.get(id);
              const keys = state?.keys ?? [];
              return (
                <SettingsListRow
                  key={id}
                  title={name}
                  caption={
                    state?.lost &&
                    t("settings.shortcuts.lost", {
                      key: typedKeys(state.lost.keys),
                      action: names[state.lost.to] ?? state.lost.to,
                    })
                  }
                  mark={keys.length === 0 ? undefined : <ShortcutKeys keys={keys} mac={mac} />}
                  state={keys.length === 0 ? t("settings.shortcuts.none") : undefined}
                  end={
                    <Button
                      size="target"
                      onPress={() => {
                        setChanging(id);
                      }}
                    >
                      {t("settings.shortcuts.change")}
                    </Button>
                  }
                />
              );
            })}
          </SettingsList>
        </SettingsSection>
      ))}
      <ModalPresence>
        {changing !== null && (
          <KeyDialog
            key="change"
            id={changing}
            actions={actions}
            choices={choices}
            onClose={() => {
              setChanging(null);
            }}
            t={t}
          />
        )}
        {resetting && (
          <ConfirmDialog
            key="reset"
            title={t("settings.shortcuts.reset_all.title")}
            cancel={t("settings.shortcuts.cancel")}
            confirm={t("settings.shortcuts.reset")}
            onCancel={() => {
              setResetting(false);
            }}
            onConfirm={() => {
              keep({});
              setResetting(false);
            }}
          >
            {t("settings.shortcuts.reset_all.text")}
          </ConfirmDialog>
        )}
      </ModalPresence>
    </>
  );
}

/** The screen of the keyboard shortcuts. */
export function ShortcutSettings({ back, shortcuts }: SettingsEntryProps) {
  const { t } = stringsIn(useLocale().locale);
  const on = useSyncExternalStore(watchCharacterKeys, readCharacterKeys, () => true);
  return (
    <SettingsScreen icon="shortcuts" title={t("settings.entry.shortcuts")} back={back}>
      <SettingsSection heading={t("settings.shortcuts.keys")}>
        <Toggle
          page={page}
          label={t("settings.shortcuts.characters")}
          about={t("settings.shortcuts.characters.about")}
          on={on}
          onChange={(chosen) => {
            keepCharacterKeys(chosen);
            return Promise.resolve();
          }}
        />
      </SettingsSection>
      {shortcuts !== undefined && <Keys actions={shortcuts} t={t} />}
    </SettingsScreen>
  );
}
