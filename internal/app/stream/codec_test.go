// SPDX-License-Identifier: AGPL-3.0-only

package stream

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestSignalRoundTrips(t *testing.T) {
	for _, e := range []Event{
		{Kind: KindHomeEntry, EntryID: "0199f0a8-0000-7000-8000-000000000001"},
		{Kind: KindHomeEntry, EntryID: "0199f0a8-0000-7000-8000-000000000001", AuthorAccountID: "0199f0a8-0000-7000-8000-000000000002"},
		{Kind: KindNotifications, AccountID: "0199f0a8-0000-7000-8000-000000000002"},
		{Kind: KindNotificationsRead, AccountID: "0199f0a8-0000-7000-8000-000000000002"},
		{Kind: KindNotificationsRead, AccountID: "0199f0a8-0000-7000-8000-000000000002", NotificationIDs: "0199f0a8-0000-7000-8000-000000000007"},
		{Kind: KindConversation, AccountID: "0199f0a8-0000-7000-8000-000000000002", ConversationID: "0199f0a8-0000-7000-8000-000000000005"},
		{Kind: KindBlock, AccountID: "0199f0a8-0000-7000-8000-000000000002", TargetAccountID: "0199f0a8-0000-7000-8000-000000000008"},
		{Kind: KindMute, AccountID: "0199f0a8-0000-7000-8000-000000000002", TargetAccountID: "0199f0a8-0000-7000-8000-000000000008"},
		{Kind: KindDomainMute, AccountID: "0199f0a8-0000-7000-8000-000000000002", Domain: "remote.example"},
		{Kind: KindAnnouncement, AnnouncementID: "0199f0a8-0000-7000-8000-000000000003"},
		{Kind: KindPublicEntry, EntryID: "0199f0a8-0000-7000-8000-000000000004", OnLocal: true, OnFederated: true},
		{Kind: KindPublicEntry, EntryID: "0199f0a8-0000-7000-8000-000000000004", OnLocal: true},
		{Kind: KindPublicEntry, EntryID: "0199f0a8-0000-7000-8000-000000000004", OnFederated: true},
		{Kind: KindStatusDeleted, EntryID: "0199f0a8-0000-7000-8000-000000000004", AuthorAccountID: "0199f0a8-0000-7000-8000-000000000002", Visibility: "public"},
		{Kind: KindStatusDeleted, EntryID: "0199f0a8-0000-7000-8000-000000000004", AuthorAccountID: "0199f0a8-0000-7000-8000-000000000002", AuthorDomain: "remote.example", Visibility: "private"},
		{Kind: KindVoiceRoom, RoomID: "r1"},
		{Kind: KindVoiceSignal, RoomID: "r1", MessageID: "m1", To: "s1"},
		{Kind: KindVoiceMic, RoomID: "r1", ParticipantID: "a1", On: true},
		{Kind: KindVoiceMic, RoomID: "r1", ParticipantID: "a1", On: false},
		{Kind: KindVoiceReaction, RoomID: "r1", ParticipantID: "a1", Emoji: ":blobcat:", CustomEmojiID: "ce1"},
		{Kind: KindVoiceReaction, RoomID: "r1", ParticipantID: "a1", Emoji: "👏"},
		{Kind: KindVoiceMute, RoomID: "r1", SessionID: "s1", By: "a2"},
		{Kind: KindTLSCertificate, Host: "social.example", CertificateID: "0199f0a8-0000-7000-8000-000000000006"},
	} {
		b, err := encodeSignal("p1", e)
		if err != nil {
			t.Fatalf("encode %+v: %v", e, err)
		}
		origin, got, err := decodeSignal(b)
		if err != nil || origin != "p1" || got != e {
			t.Errorf("decode %s = %q, %+v, %v; want p1, %+v", b, origin, got, err, e)
		}
	}
	b, _ := encodeSignal("p1", Event{Kind: KindHomeEntry, EntryID: "0199f0a8-0000-7000-8000-000000000001"})
	if want := `{"v":1,"o":"p1","k":"home_entry","e":"0199f0a8-0000-7000-8000-000000000001"}`; string(b) != want {
		t.Errorf("payload = %s, want %s", b, want)
	}
	b, _ = encodeSignal("p1", Event{Kind: KindNotifications, AccountID: "0199f0a8-0000-7000-8000-000000000002"})
	if want := `{"v":1,"o":"p1","k":"notifications","a":"0199f0a8-0000-7000-8000-000000000002"}`; string(b) != want {
		t.Errorf("payload = %s, want %s", b, want)
	}
	b, _ = encodeSignal("p1", Event{Kind: KindConversation, AccountID: "0199f0a8-0000-7000-8000-000000000002", ConversationID: "0199f0a8-0000-7000-8000-000000000005"})
	if want := `{"v":1,"o":"p1","k":"conversation","a":"0199f0a8-0000-7000-8000-000000000002","e":"0199f0a8-0000-7000-8000-000000000005"}`; string(b) != want {
		t.Errorf("payload = %s, want %s", b, want)
	}
	b, _ = encodeSignal("p1", Event{Kind: KindAnnouncement, AnnouncementID: "0199f0a8-0000-7000-8000-000000000003"})
	if want := `{"v":1,"o":"p1","k":"announcement","n":"0199f0a8-0000-7000-8000-000000000003"}`; string(b) != want {
		t.Errorf("payload = %s, want %s", b, want)
	}
	b, _ = encodeSignal("p1", Event{Kind: KindPublicEntry, EntryID: "0199f0a8-0000-7000-8000-000000000004", OnLocal: true, OnFederated: true})
	if want := `{"v":1,"o":"p1","k":"public_entry","e":"0199f0a8-0000-7000-8000-000000000004","tl":["local","federated"]}`; string(b) != want {
		t.Errorf("payload = %s, want %s", b, want)
	}
	b, _ = encodeSignal("p1", Event{Kind: KindStatusDeleted, EntryID: "s1", AuthorAccountID: "a1", AuthorDomain: "remote.example", Visibility: "public"})
	if want := `{"v":1,"o":"p1","k":"status_deleted","e":"s1","u":"a1","d":"remote.example","vis":"public"}`; string(b) != want {
		t.Errorf("payload = %s, want %s", b, want)
	}
	for e, want := range map[Event]string{
		{Kind: KindBlock, AccountID: "a1", TargetAccountID: "a2"}:                                              `{"v":1,"o":"p1","k":"block","a":"a1","e":"a2"}`,
		{Kind: KindMute, AccountID: "a1", TargetAccountID: "a2"}:                                               `{"v":1,"o":"p1","k":"mute","a":"a1","e":"a2"}`,
		{Kind: KindDomainMute, AccountID: "a1", Domain: "remote.example"}:                                      `{"v":1,"o":"p1","k":"domain_mute","a":"a1","e":"remote.example"}`,
		{Kind: KindVoiceRoom, RoomID: "r1"}:                                                                    `{"v":1,"o":"p1","k":"voice_room","r":"r1"}`,
		{Kind: KindVoiceSignal, RoomID: "r1", MessageID: "m1", To: "s1"}:                                       `{"v":1,"o":"p1","k":"voice_signal","r":"r1","m":"m1","t":"s1"}`,
		{Kind: KindVoiceMic, RoomID: "r1", ParticipantID: "a1"}:                                                `{"v":1,"o":"p1","k":"voice_mic","r":"r1","p":"a1","on":false}`,
		{Kind: KindVoiceReaction, RoomID: "r1", ParticipantID: "a1", Emoji: "👏"}:                               `{"v":1,"o":"p1","k":"voice_reaction","e":"👏","r":"r1","p":"a1"}`,
		{Kind: KindVoiceReaction, RoomID: "r1", ParticipantID: "a1", Emoji: ":blobcat:", CustomEmojiID: "ce1"}: `{"v":1,"o":"p1","k":"voice_reaction","e":":blobcat:","r":"r1","p":"a1","ce":"ce1"}`,
		{Kind: KindVoiceMute, RoomID: "r1", SessionID: "s1", By: "a2"}:                                         `{"v":1,"o":"p1","k":"voice_mute","r":"r1","s":"s1","b":"a2"}`,
		{Kind: KindTLSCertificate, Host: "social.example", CertificateID: "c1"}:                                `{"v":1,"o":"p1","k":"tls_certificate","h":"social.example","c":"c1"}`,
	} {
		if b, _ := encodeSignal("p1", e); string(b) != want {
			t.Errorf("payload = %s, want %s", b, want)
		}
	}
}

// TestFullNotificationsReadSignal checks that a signal of the most notifications that one names,
// from an origin as long as a process ID, fits MaxPayloadSize and round-trips.
func TestFullNotificationsReadSignal(t *testing.T) {
	const origin = "0199f0a8-0000-7000-8000-0000000000ff"
	ids := make([]string, MaxNotificationIDs)
	for i := range ids {
		ids[i] = fmt.Sprintf("0199f0a8-0000-7000-8000-%012d", i)
	}
	e := Event{Kind: KindNotificationsRead, AccountID: "0199f0a8-0000-7000-8000-000000000002", NotificationIDs: strings.Join(ids, ",")}
	b, err := encodeSignal(origin, e)
	if err != nil {
		t.Fatalf("encode %d notifications: %v", len(ids), err)
	}
	if len(b) > MaxPayloadSize {
		t.Errorf("the signal has %d bytes, more than %d", len(b), MaxPayloadSize)
	}
	if from, got, err := decodeSignal(b); err != nil || from != origin || got != e {
		t.Errorf("decode %s = %q, %+v, %v; want %s, %+v", b, from, got, err, origin, e)
	}
}

func TestSignalSizeLimit(t *testing.T) {
	if _, err := encodeSignal("p1", Event{Kind: KindHomeEntry, EntryID: strings.Repeat("x", MaxPayloadSize)}); err == nil {
		t.Error("a signal over MaxPayloadSize was encoded")
	}
}

func TestSignalDecodeRejects(t *testing.T) {
	for payload, want := range map[string]error{
		`{"v":2,"o":"p1","k":"home_entry","e":"0199f0a8-0000-7000-8000-000000000001"}`:                  errUnknownVersion,
		`{"o":"p1","k":"home_entry","e":"0199f0a8-0000-7000-8000-000000000001"}`:                        errUnknownVersion,
		`{"v":1,"o":"p1","k":"home_entry"}`:                                                             errMalformedSignal,
		`{"v":1,"o":"p1","k":"notifications","e":"0199f0a8-0000-7000-8000-000000000001"}`:               errMalformedSignal,
		`{"v":1,"o":"p1","k":"reaction","e":"0199f0a8-0000-7000-8000-000000000001"}`:                    errMalformedSignal,
		`{"v":1,"o":"p1","k":"announcement","a":"0199f0a8-0000-7000-8000-000000000002"}`:                errMalformedSignal,
		`{"v":1,"o":"p1","k":"public_entry","tl":["local"]}`:                                            errMalformedSignal,
		`{"v":1,"o":"p1","k":"public_entry","e":"0199f0a8-0000-7000-8000-000000000004"}`:                errMalformedSignal,
		`{"v":1,"o":"p1","k":"public_entry","e":"0199f0a8-0000-7000-8000-000000000004","tl":["home"]}`:  errMalformedSignal,
		`{"v":1,"o":"p1","k":"status_deleted","e":"s1","vis":"public"}`:                                 errMalformedSignal,
		`{"v":1,"o":"p1","k":"status_deleted","e":"s1","u":"a1"}`:                                       errMalformedSignal,
		`{"v":1,"o":"p1","k":"voice_room"}`:                                                             errMalformedSignal,
		`{"v":1,"o":"p1","k":"voice_signal","r":"r1"}`:                                                  errMalformedSignal,
		`{"v":1,"o":"p1","k":"voice_signal","r":"r1","m":"m1"}`:                                         errMalformedSignal,
		`{"v":1,"o":"p1","k":"voice_mic","r":"r1","p":"a1"}`:                                            errMalformedSignal,
		`{"v":1,"o":"p1","k":"voice_reaction","r":"r1","p":"a1"}`:                                       errMalformedSignal,
		`{"v":1,"o":"p1","k":"voice_reaction","r":"r1","p":"a1","e":"` + strings.Repeat("x", 65) + `"}`: errMalformedSignal,
		`{"v":1,"o":"p1","k":"voice_mute","r":"r1","s":"s1"}`:                                           errMalformedSignal,
		`{"v":1,"o":"p1","k":"tls_certificate","h":"social.example"}`:                                   errMalformedSignal,
		`{"v":1,"o":"p1","k":"tls_certificate","c":"c1"}`:                                               errMalformedSignal,
		`not json`: errMalformedSignal,
	} {
		if _, _, err := decodeSignal([]byte(payload)); !errors.Is(err, want) {
			t.Errorf("decode %s: %v, want %v", payload, err, want)
		}
	}
}
