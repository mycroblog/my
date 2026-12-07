// SPDX-License-Identifier: AGPL-3.0-only

package stream_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/mycroblog/my/internal/app/stream"
)

const otherEntryID = "0199f0a8-0000-7000-8000-000000000002"

// changed is a KindStatusChanged signal of entry with visibility v, which tells the signals of one
// status apart.
func changed(entry, v string) stream.Event {
	return stream.Event{Kind: stream.KindStatusChanged, EntryID: entry, AuthorAccountID: bobID, Visibility: v}
}

// drain returns the signals that s holds now, without waiting.
func drain(s stream.Subscription) []stream.Event {
	var got []stream.Event
	for {
		select {
		case e := <-s.Events():
			got = append(got, e)
		default:
			return got
		}
	}
}

// withoutSeq returns e with ChangeSeq zero, to compare it with what was published.
func withoutSeq(e stream.Event) stream.Event {
	e.ChangeSeq = 0
	return e
}

// TestHubCoalescesTheChangesOfAStatus checks that the Hub delivers the first KindStatusChanged
// signal of a status at once, holds those that follow within DefaultChangeInterval, and delivers
// only the last of them when the interval ends; and that the next delivery of the status, too,
// waits for the interval after that one.
func TestHubCoalescesTheChangesOfAStatus(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := stream.NewHub(stream.HubOptions{})
		defer h.Close()
		s, err := h.Subscribe(t.Context(), aliceID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()

		h.Publish(changed(entryID, "public"))
		synctest.Wait()
		got := drain(s)
		if len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "public") {
			t.Fatalf("after the first signal: %+v, want it at once", got)
		}
		first := got[0].ChangeSeq
		if first == 0 {
			t.Errorf("the first delivery has ChangeSeq 0, want it numbered")
		}

		// A burst within the interval: nothing until the interval ends, then only the last.
		for _, v := range []string{"unlisted", "private", "direct"} {
			advance(300 * time.Millisecond)
			h.Publish(changed(entryID, v))
		}
		synctest.Wait()
		if got := drain(s); len(got) != 0 {
			t.Fatalf("within the interval: %+v, want nothing", got)
		}
		advance(stream.DefaultChangeInterval - 900*time.Millisecond - time.Millisecond)
		if got := drain(s); len(got) != 0 {
			t.Fatalf("just before the interval ends: %+v, want nothing", got)
		}
		advance(time.Millisecond)
		got = drain(s)
		if len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "direct") {
			t.Fatalf("when the interval ends: %+v, want the last signal alone", got)
		}
		if got[0].ChangeSeq == first {
			t.Errorf("the trailing delivery has ChangeSeq %d, the same as the first", got[0].ChangeSeq)
		}

		// A signal right after the trailing delivery waits for the interval after it.
		advance(500 * time.Millisecond)
		h.Publish(changed(entryID, "public"))
		synctest.Wait()
		if got := drain(s); len(got) != 0 {
			t.Fatalf("500ms after the trailing delivery: %+v, want nothing", got)
		}
		advance(stream.DefaultChangeInterval - 500*time.Millisecond)
		if got := drain(s); len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "public") {
			t.Fatalf("an interval after the trailing delivery: %+v, want the held signal", got)
		}

		// After an interval without signals, the next one is delivered at once.
		advance(stream.DefaultChangeInterval + time.Second)
		if got := drain(s); len(got) != 0 {
			t.Fatalf("a quiet interval delivered %+v", got)
		}
		h.Publish(changed(entryID, "unlisted"))
		synctest.Wait()
		if got := drain(s); len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "unlisted") {
			t.Fatalf("after a quiet interval: %+v, want the signal at once", got)
		}
	})
}

// TestHubCoalescesEachStatusApart checks that the signals of one status do not hold those of
// another, and that HubOptions.ChangeInterval sets the interval.
func TestHubCoalescesEachStatusApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = 5 * time.Second
		h := stream.NewHub(stream.HubOptions{ChangeInterval: interval})
		defer h.Close()
		s, err := h.Subscribe(t.Context(), aliceID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()

		h.Publish(changed(entryID, "public"))
		h.Publish(changed(otherEntryID, "public"))
		h.Publish(changed(entryID, "private"))
		synctest.Wait()
		got := drain(s)
		if len(got) != 2 || withoutSeq(got[0]) != changed(entryID, "public") || withoutSeq(got[1]) != changed(otherEntryID, "public") {
			t.Fatalf("at once: %+v, want the first signal of each status", got)
		}
		if got[0].ChangeSeq == got[1].ChangeSeq {
			t.Errorf("two deliveries share ChangeSeq %d", got[0].ChangeSeq)
		}
		advance(stream.DefaultChangeInterval)
		if got := drain(s); len(got) != 0 {
			t.Fatalf("after the default interval, with a longer one set: %+v, want nothing", got)
		}
		advance(interval - stream.DefaultChangeInterval)
		if got := drain(s); len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "private") {
			t.Fatalf("when the set interval ends: %+v, want the held signal", got)
		}
	})
}

// TestHubSendsTheChangesToEveryStream checks that a KindStatusChanged signal goes to every
// account and timeline subscription, as one delivery with the same ChangeSeq.
func TestHubSendsTheChangesToEveryStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := stream.NewHub(stream.HubOptions{})
		defer h.Close()
		var subs []stream.Subscription
		for _, open := range []func() (stream.Subscription, error){
			func() (stream.Subscription, error) { return h.Subscribe(t.Context(), aliceID) },
			func() (stream.Subscription, error) { return h.Subscribe(t.Context(), bobID) },
			func() (stream.Subscription, error) {
				return h.SubscribeTimeline(t.Context(), aliceID, stream.TimelineLocal)
			},
			func() (stream.Subscription, error) {
				return h.SubscribeTimeline(t.Context(), bobID, stream.TimelineFederated)
			},
		} {
			s, err := open()
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			subs = append(subs, s)
		}

		h.Publish(changed(entryID, "public"))
		synctest.Wait()
		var seq uint64
		for i, s := range subs {
			got := drain(s)
			if len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "public") {
				t.Fatalf("subscription %d: %+v, want the signal", i, got)
			}
			if i == 0 {
				seq = got[0].ChangeSeq
			} else if got[0].ChangeSeq != seq {
				t.Errorf("subscription %d: ChangeSeq %d, want %d as the others", i, got[0].ChangeSeq, seq)
			}
		}
	})
}

// TestHubWithoutStreamsHoldsNoChange checks that a Hub without subscriptions drops a
// KindStatusChanged signal and holds nothing for the status: a stream that subscribes then gets
// the next signal of the status at once.
func TestHubWithoutStreamsHoldsNoChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := stream.NewHub(stream.HubOptions{})
		defer h.Close()
		h.Publish(changed(entryID, "public"))
		synctest.Wait()

		s, err := h.Subscribe(t.Context(), aliceID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		h.Publish(changed(entryID, "private"))
		synctest.Wait()
		if got := drain(s); len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "private") {
			t.Fatalf("the first signal with a stream: %+v, want it at once", got)
		}
		advance(stream.DefaultChangeInterval)
		if got := drain(s); len(got) != 0 {
			t.Errorf("the signal published without streams was delivered later: %+v", got)
		}
	})
}

// TestRelayCoalescesTheChangesOfEveryProcess checks that a KindStatusChanged signal crosses the
// Bus with its status, author, domain, and visibility, that the receiving process numbers it, and
// that it coalesces the signals of one status from every process together.
func TestRelayCoalescesTheChangesOfEveryProcess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		broker := stream.NewMemoryBroker()
		sender := stream.NewRelay(broker.Bus(), stream.RelayOptions{})
		defer closeRelay(t, sender)
		receiver := stream.NewRelay(broker.Bus(), stream.RelayOptions{})
		defer closeRelay(t, receiver)
		s, err := receiver.Subscribe(t.Context(), aliceID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()

		remote := stream.Event{
			Kind: stream.KindStatusChanged, EntryID: entryID, AuthorAccountID: bobID,
			AuthorDomain: "remote.example", Visibility: "unlisted", ChangeSeq: 41,
		}
		sender.Publish(remote)
		synctest.Wait()
		got := drain(s)
		want := remote
		want.ChangeSeq = 0
		if len(got) != 1 || withoutSeq(got[0]) != want {
			t.Fatalf("received %+v, want %+v", got, want)
		}
		if got[0].ChangeSeq == 0 || got[0].ChangeSeq == 41 {
			t.Errorf("ChangeSeq = %d, want the receiving Hub's own number", got[0].ChangeSeq)
		}

		// The receiver's own signal of the status within the interval is held with the sender's.
		advance(time.Second)
		receiver.Publish(changed(entryID, "private"))
		synctest.Wait()
		if got := drain(s); len(got) != 0 {
			t.Fatalf("within the interval: %+v, want nothing", got)
		}
		advance(stream.DefaultChangeInterval - time.Second)
		if got := drain(s); len(got) != 1 || withoutSeq(got[0]) != changed(entryID, "private") {
			t.Fatalf("when the interval ends: %+v, want the held signal", got)
		}
	})
}
