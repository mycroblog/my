// SPDX-License-Identifier: AGPL-3.0-only

// The settings of a voice chat room's sound (ADR-0100 §5, ADR-0101 §7), which one of the room's controls opens: on a
// phone a sheet, from a tablet a popover (the app's MenuSheet):
//
// - The microphone the call takes, for a reader who speaks, may speak, or asked to: its choice, that it went away and
//   the default took over, and, for a speaker, what mutes it and how loud it hears them, since the sheet covers the
//   room's own Mute.
// - Where the room's sound plays, or, where the browser lets no page choose it, that sentence.
// - What the browser does to the microphone, kept on this device (processing.ts).
// - For a host and the co-hosts, the sound of a raised hand on this device (hand-sound.ts).
// - Stop speaking, in words, last and apart, so that it is not taken for Mute: it waits for the server, then the
//   settings close, or they stay and say by it that it did not finish.
//
// Its parts are those of when it opened until it closed, disabled where the reader's place in the room no longer has
// them: a part that went would move the next one under the finger. What it says is said in a live region of its own,
// since the page's is behind it.

import {
  Box,
  Button,
  ChoiceList,
  FormPopup,
  GroupHeading,
  MicrophoneCheck,
  RoomControl,
  Select,
  Spoken,
  Stack,
} from "@my/design-system";
import { audioInputs, audioOutputs, watchMediaDevices, type AudioDevice } from "@my/platform";
import type { MicrophoneProcessing } from "@my/rtc";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { stringsIn } from "../locale";
import { handSoundOn, keepHandSound } from "./hand-sound";
import { runsRoom } from "./hands";
import { usesMicrophone } from "./lines";
import { keepProcessing, keptProcessing, processingKinds } from "./processing";
import type { VoiceCall, VoiceCallState } from "./voice-call";

type T = ReturnType<typeof stringsIn>["t"];
/** What a part says once, in the settings' live region. */
type Say = (words: string) => void;

/** How long the words say that the microphone hears the reader after they fell silent, so that a pause changes none. */
const heardHold = 3_000;

/** A part of the settings under its heading. */
function Part({ name, children }: { name: string; children: ReactNode }) {
  return (
    <Stack gap="entry-line">
      <GroupHeading>{name}</GroupHeading>
      {children}
    </Stack>
  );
}

/** The choices of a part: a list's own room under its options is not added to the space between the parts. */
function Choices({ children }: { children: ReactNode }) {
  return (
    <Box text="body" spaceBelow="choice-rest">
      {children}
    </Box>
  );
}

/** A quiet line of a part. */
function Note({ children }: { children: string }) {
  return (
    <Box as="p" text="caption" tone="muted" dir="auto">
      {children}
    </Box>
  );
}

/** The devices `list` gives, read again when the media devices change; the default is the choice of `""`. */
function useAudioDevices(list: () => Promise<readonly AudioDevice[]>): readonly AudioDevice[] {
  const [found, setFound] = useState<readonly AudioDevice[]>([]);
  useEffect(() => {
    let live = true;
    const read = () => {
      void list().then((all) => {
        if (live) setFound(all.filter((d) => d.id !== "" && d.id !== "default"));
      });
    };
    read();
    const unwatch = watchMediaDevices(read);
    return () => {
      live = false;
      unwatch();
    };
  }, [list]);
  return found;
}

/**
 * The choice of the microphone the call takes, kept by its session: a listener's choice applies when they speak, and
 * the choice goes back to the default when its device goes away.
 */
function InputChoice({ call, disabled, t }: { call: VoiceCall; disabled: boolean; t: T }) {
  const inputs = useAudioDevices(audioInputs);
  const [chosen, setChosen] = useState(() => call.audio.snapshot().inputDevice);
  useEffect(() => call.audio.on("inputDevice", setChosen), [call]);
  const options = [
    { value: "", label: t("voice.input_default") },
    ...inputs.map((d, i) => ({ value: d.id, label: d.label || t("voice.input_unnamed", { number: i + 1 }) })),
  ];
  return (
    <Box>
      <Select
        label={t("voice.input")}
        options={options}
        value={chosen}
        isDisabled={disabled}
        onChange={(id) => {
          setChosen(id);
          call.chooseInput(id).catch(() => {
            // The call still takes the microphone it took: the choice shows that.
            setChosen(call.audio.snapshot().inputDevice);
          });
        }}
      />
    </Box>
  );
}

/** Whether the microphone heard the reader just now, a pause between two sentences included. */
function useHeardLately(talking: boolean): boolean {
  const [lately, setLately] = useState(talking);
  if (talking && !lately) setLately(true);
  useEffect(() => {
    if (talking || !lately) return undefined;
    const timer = setTimeout(() => {
      setLately(false);
    }, heardHold);
    return () => {
      clearTimeout(timer);
    };
  }, [talking, lately]);
  return talking || lately;
}

/** What mutes a speaker's microphone, how loud it hears them, and the words of it. */
function Hearing({ call, state, t }: { call: VoiceCall; state: VoiceCallState; t: T }) {
  const heard = useHeardLately(state.microphone && state.talking.has(state.session));
  const speaker = state.self?.role === "speaker";
  return (
    <MicrophoneCheck
      watch={call.watchLevel}
      on={state.microphone}
      control={
        <Button
          size="timeline"
          touch
          isDisabled={!speaker}
          busy={state.micPending && state.micWanted}
          onPress={() => {
            call.setMicrophone(!state.micWanted).catch(() => undefined);
          }}
        >
          {t(state.micWanted ? "voice.mute" : "voice.unmute")}
        </Button>
      }
    >
      {t("voice.input_level", { state: !state.microphone ? "off" : heard ? "heard" : "silent" })}
    </MicrophoneCheck>
  );
}

/** The choice of where the room's sound plays, kept with the call; the sentence that it cannot be made here. */
function OutputChoice({ call, t }: { call: VoiceCall; t: T }) {
  const outputs = useAudioDevices(audioOutputs);
  const [chosen, setChosen] = useState(call.outputDevice);
  if (!call.audio.capabilities.outputSelection)
    return (
      <Box as="p" text="body" tone="muted" dir="auto">
        {t("voice.output_unavailable")}
      </Box>
    );
  const options = [
    { value: "", label: t("voice.output_default") },
    ...outputs.map((o, i) => ({ value: o.id, label: o.label || t("voice.output_unnamed", { number: i + 1 }) })),
  ];
  return (
    <Box>
      <Select
        label={t("voice.output")}
        options={options}
        value={chosen}
        onChange={(id) => {
          setChosen(id);
          call.chooseOutput(id).catch(() => {
            // The sound still plays where it played: the choice shows that.
            setChosen(call.outputDevice);
          });
        }}
      />
    </Box>
  );
}

/**
 * What the browser does to the reader's microphone, each on or off, for this call and the next ones on this device: a
 * change takes the microphone again when the call holds it, and is undone, and said, when the browser does not give it.
 */
function Processing({ call, disabled, say, t }: { call: VoiceCall; disabled: boolean; say: Say; t: T }) {
  const [chosen, setChosen] = useState(keptProcessing);
  const [failed, setFailed] = useState(false);
  // What the call takes the microphone with, and the latest choice, which alone is undone: the changes apply in order.
  const applied = useRef(chosen);
  const latest = useRef(chosen);
  const words = {
    noiseSuppression: { label: t("voice.noise_suppression"), about: t("voice.noise_suppression_about") },
    autoGainControl: { label: t("voice.auto_gain"), about: undefined },
    echoCancellation: { label: t("voice.echo_cancellation"), about: t("voice.echo_cancellation_about") },
  };
  const choose = (next: MicrophoneProcessing) => {
    latest.current = next;
    setChosen(next);
    setFailed(false);
    call.audio.setProcessing(next).then(
      () => {
        applied.current = next;
        keepProcessing(next);
      },
      () => {
        if (latest.current !== next) return;
        setChosen(applied.current);
        setFailed(true);
        say(t("voice.processing_failed"));
      },
    );
  };
  return (
    <Part name={t("voice.processing")}>
      <Choices>
        <ChoiceList
          label={t("voice.processing")}
          multiple
          disabled={disabled}
          items={processingKinds.map((kind) => ({
            key: kind,
            label: words[kind].label,
            nested: words[kind].about,
          }))}
          chosen={processingKinds.flatMap((kind, i) => (chosen[kind] ? [i] : []))}
          onChange={(on) => {
            choose({
              noiseSuppression: on.includes(processingKinds.indexOf("noiseSuppression")),
              autoGainControl: on.includes(processingKinds.indexOf("autoGainControl")),
              echoCancellation: on.includes(processingKinds.indexOf("echoCancellation")),
            });
          }}
        />
      </Choices>
      {failed && <Box as="p">{t("voice.processing_failed")}</Box>}
    </Part>
  );
}

/** Whether a raised hand sounds on this device. */
function HandSound({ disabled, t }: { disabled: boolean; t: T }) {
  const [on, setOn] = useState(handSoundOn);
  return (
    <Part name={t("voice.host.hands_name")}>
      <Choices>
        <ChoiceList
          label={t("voice.host.hands_name")}
          multiple
          disabled={disabled}
          items={[{ key: "sound", label: t("voice.host.hand_sound") }]}
          chosen={on ? [0] : []}
          onChange={(chosen) => {
            setOn(chosen.length > 0);
            keepHandSound(chosen.length > 0);
          }}
        />
      </Choices>
    </Part>
  );
}

/** What of the settings the reader's place in the room has. */
const partsOf = (state: VoiceCallState) => ({
  microphone: usesMicrophone(state),
  speaks: state.self?.role === "speaker",
  runs: runsRoom(state.self),
});

/** What the settings hold, mounted as they open. */
function SoundPanel({
  call,
  state,
  stopping,
  stopFailed,
  onStop,
  t,
}: {
  call: VoiceCall;
  state: VoiceCallState;
  stopping: boolean;
  stopFailed: boolean;
  onStop: () => void;
  t: T;
}) {
  const [parts] = useState(() => partsOf(state));
  const now = partsOf(state);
  const [told, setTold] = useState<{ words: string; n: number } | null>(null);
  const say: Say = (words) => {
    setTold((before) => ({ words, n: (before?.n ?? 0) + 1 }));
  };
  const lost = state.inputLost;
  return (
    <>
      <div role="status">
        {parts.microphone && lost && <Spoken>{t("voice.input_lost")}</Spoken>}
        {told !== null && <Spoken key={told.n}>{told.words}</Spoken>}
        {stopFailed && <Spoken>{t("voice.act_failed", { action: "listen" })}</Spoken>}
      </div>
      <Stack gap="entry-room">
        {parts.microphone && (
          <Part name={t("voice.input")}>
            <Stack gap="screen-field-gap">
              <Stack gap="entry-line">
                <InputChoice call={call} disabled={!now.microphone} t={t} />
                {lost && <Note>{t("voice.input_lost")}</Note>}
              </Stack>
              {parts.speaks && <Hearing call={call} state={state} t={t} />}
            </Stack>
          </Part>
        )}
        <Part name={t("voice.output")}>
          <OutputChoice call={call} t={t} />
        </Part>
        {parts.microphone && <Processing call={call} disabled={!now.microphone} say={say} t={t} />}
        {parts.runs && <HandSound disabled={!now.runs} t={t} />}
        {parts.speaks && (
          <Stack gap="entry-line">
            <Box>
              <Button size="timeline" touch busy={stopping} isDisabled={!now.speaks && !stopping} onPress={onStop}>
                {t("voice.listen_again")}
              </Button>
            </Box>
            {stopFailed && <Box as="p">{t("voice.act_failed", { action: "listen" })}</Box>}
          </Stack>
        )}
      </Stack>
    </>
  );
}

/** The room's control that opens the settings of its sound. */
export function SoundSettings({
  call,
  state,
  onStopFailed,
  t,
}: {
  call: VoiceCall;
  state: VoiceCallState;
  /** Stop speaking did not finish once the settings had closed: the room says it. */
  onStopFailed: () => void;
  t: T;
}) {
  const [open, setOpen] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [stopFailed, setStopFailed] = useState(false);
  /** Whether the settings are open now, for an answer that comes later. */
  const shown = useRef(false);
  const show = (now: boolean) => {
    shown.current = now;
    setOpen(now);
    if (now) setStopFailed(false);
  };
  return (
    <FormPopup
      open={open}
      onOpenChange={show}
      settings
      label={t("voice.sound")}
      trigger={<RoomControl icon="display" label={t("voice.sound")} />}
    >
      <SoundPanel
        call={call}
        state={state}
        stopping={stopping}
        stopFailed={stopFailed}
        onStop={() => {
          setStopping(true);
          setStopFailed(false);
          call.act("listen").then(
            () => {
              setStopping(false);
              show(false);
            },
            () => {
              setStopping(false);
              if (shown.current) setStopFailed(true);
              else onStopFailed();
            },
          );
        }}
        t={t}
      />
    </FormPopup>
  );
}
