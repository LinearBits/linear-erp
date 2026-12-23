package cluster

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// room is a transport between the buses of one test.
type room struct {
	mu      sync.Mutex
	members map[chan string]struct{}
}

func (r *room) send(ctx context.Context, messages []string) error {
	r.mu.Lock()
	members := slices.Collect(maps.Keys(r.members))
	r.mu.Unlock()
	for _, ch := range members {
		for _, m := range messages {
			select {
			case ch <- m:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return nil
}

func (r *room) receive(ctx context.Context, _ time.Duration, ready func(), deliver func(string)) error {
	ch := make(chan string, 2*queueSize)
	r.mu.Lock()
	r.members[ch] = struct{}{}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.members, ch)
		r.mu.Unlock()
	}()
	ready()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-ch:
			deliver(m)
		}
	}
}

func start(t *testing.T, bus *Bus) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); bus.Run(ctx) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

func peersOf(b *Bus) int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.peers)
}

func TestAServerAloneKeepsToItself(t *testing.T) {
	var none *Bus
	none.Handle("x", nil)
	none.Tell("x", "y")
	none.Run(context.Background())
	if none.HasPeers() || none.Publish(context.Background(), "x", "y") != nil {
		t.Fatal("no bus means no peers and nothing sent")
	}

	alone := newBus(&room{members: map[chan string]struct{}{}}, time.Hour)
	if !alone.HasPeers() {
		t.Fatal("until the others had time to answer they may be there")
	}
	alone.started = time.Now().Add(-time.Minute)
	heard := false
	alone.HandleText("x", func(string) { heard = true })
	start(t, alone)
	alone.Tell("x", "y")
	time.Sleep(50 * time.Millisecond)
	if alone.HasPeers() || heard {
		t.Fatalf("peers=%v heard its own message=%v", alone.HasPeers(), heard)
	}
}

func TestServersFindAndLoseEachOther(t *testing.T) {
	r := &room{members: map[chan string]struct{}{}}
	a, b := newBus(r, time.Hour), newBus(r, time.Hour)
	var mu sync.Mutex
	var got []string
	joined, left := 0, 0
	b.HandleText("x", func(text string) {
		if text == "bad" {
			panic("a bad message")
		}
		mu.Lock()
		got = append(got, text)
		mu.Unlock()
	})
	a.OnJoin(func() { mu.Lock(); joined++; mu.Unlock() })
	a.OnLeave(func(string) { mu.Lock(); left++; mu.Unlock() })
	start(t, a)
	stopB := start(t, b)
	eventually(t, "the two do not see each other", func() bool { return peersOf(a) == 1 && peersOf(b) == 1 })

	for _, text := range []string{"1", "bad", "2", "3"} {
		a.Tell("x", text)
	}
	eventually(t, "the messages did not arrive", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 3 })
	mu.Lock()
	if strings.Join(got, "") != "123" {
		t.Fatalf("messages = %v, want them in order and past the bad one", got)
	}
	mu.Unlock()

	stopB()
	eventually(t, "a server that stopped is still counted", func() bool { return peersOf(a) == 0 })
	mu.Lock()
	defer mu.Unlock()
	if joined == 0 || left != 1 {
		t.Fatalf("joined=%d left=%d", joined, left)
	}
	if err := a.Publish(context.Background(), "x", strings.Repeat("x", maxMessage)); err == nil {
		t.Fatal("a message PostgreSQL cannot carry must be refused")
	}
}

func TestALostMessageIsAnnounced(t *testing.T) {
	r := &room{members: map[chan string]struct{}{}}
	a, b := newBus(r, time.Hour), newBus(r, time.Hour)
	gaps := make(chan struct{}, 10)
	b.OnGap(func() { gaps <- struct{}{} })
	for range queueSize + 1 {
		a.Tell("x", "y")
	}
	start(t, b)
	eventually(t, "b is not listening", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.members) == 1 })
	start(t, a)
	select {
	case <-gaps:
	case <-time.After(10 * time.Second):
		t.Fatal("the others were not told that a message was lost")
	}
}

// flaky is a room whose connection the test cuts, for sending, receiving or both.
type flaky struct {
	*room
	mu              sync.Mutex
	noSend, noReach bool
	cut             context.CancelFunc
}

func (f *flaky) set(noSend, noReach bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noSend, f.noReach = noSend, noReach
	if noReach && f.cut != nil {
		f.cut()
	}
}

func (f *flaky) send(ctx context.Context, messages []string) error {
	f.mu.Lock()
	off := f.noSend
	f.mu.Unlock()
	if off {
		return errors.New("no connection")
	}
	return f.room.send(ctx, messages)
}

func (f *flaky) receive(ctx context.Context, silence time.Duration, ready func(), deliver func(string)) error {
	f.mu.Lock()
	if f.noReach {
		f.mu.Unlock()
		return errors.New("no connection")
	}
	ctx, f.cut = context.WithCancel(ctx)
	f.mu.Unlock()
	return f.room.receive(ctx, silence, ready, deliver)
}

// The announcement that a message was lost goes out over the connection that
// lost it, so it is repeated until it went through.
func TestALostMessageIsAnnouncedWhenTheConnectionIsBack(t *testing.T) {
	r := &room{members: map[chan string]struct{}{}}
	line := &flaky{room: r}
	a, b := newBus(line, 20*time.Millisecond), newBus(r, time.Hour)
	gaps := make(chan struct{}, 10)
	b.OnGap(func() { gaps <- struct{}{} })
	start(t, a)
	start(t, b)
	eventually(t, "the two do not see each other", func() bool { return peersOf(a) == 1 && peersOf(b) == 1 })
	line.set(true, false)
	a.Tell("x", "a sign-out")
	time.Sleep(100 * time.Millisecond)
	line.set(false, false)
	select {
	case <-gaps:
	case <-time.After(3 * time.Second):
		t.Fatal("the other server never hears that it missed a message")
	}
}

// A server that was alone when it lost its connection has missed what another
// one said that started meanwhile.
func TestAServerThatStartedDuringAnOutageMayHaveBeenMissed(t *testing.T) {
	r := &room{members: map[chan string]struct{}{}}
	line := &flaky{room: r}
	a, b := newBus(line, time.Hour), newBus(r, time.Hour)
	gaps := make(chan struct{}, 10)
	a.OnGap(func() { gaps <- struct{}{} })
	start(t, a)
	eventually(t, "a is not listening", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.members) == 1 })
	line.set(false, true)
	eventually(t, "a is still listening", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.members) == 0 })
	start(t, b)
	b.Tell("x", "a sign-out")
	eventually(t, "b said nothing", func() bool { return len(b.queue) == 0 })
	line.set(false, false)
	select {
	case <-gaps:
	case <-time.After(2 * reconnectAfter):
		t.Fatal("a goes on with what it knew before the outage")
	}
}

func TestRedisCarriesMessages(t *testing.T) {
	mr := miniredis.RunT(t)
	client := func() *redis.Client {
		c := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	a, b := New(client(), nil), New(client(), nil)
	got := make(chan string, 1)
	b.HandleText("x", func(text string) { got <- text })
	start(t, a)
	start(t, b)
	eventually(t, "the two do not see each other", func() bool { return peersOf(a) == 1 && peersOf(b) == 1 })
	a.Tell("x", "hello")
	select {
	case text := <-got:
		if text != "hello" {
			t.Fatalf("got %q", text)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing arrived through Redis")
	}
}

func TestHitsAddUpAcrossServers(t *testing.T) {
	r := &room{members: map[chan string]struct{}{}}
	a, b := newBus(r, time.Hour), newBus(r, time.Hour)
	hitsA, hitsB := newHits(a), newHits(b)
	now := time.Now()
	hitsB.now = func() time.Time { return now }
	start(t, a)
	start(t, b)
	eventually(t, "the two do not see each other", func() bool { return peersOf(a) == 1 && peersOf(b) == 1 })

	hitsA.count("pin:1", time.Minute)
	seen := func(window time.Duration) int {
		return hitsB.between("pin:1", now.Add(-window), now.Add(time.Second))
	}
	eventually(t, "the first use was not told at once", func() bool { return seen(time.Minute) == 1 })
	for range 4 {
		hitsA.count("pin:1", time.Minute)
	}
	hitsA.flush()
	eventually(t, "the uses do not add up", func() bool { return seen(time.Minute) == 5 })
	if n := hitsA.between("pin:1", now.Add(-time.Minute), now.Add(time.Hour)); n != 0 {
		t.Fatalf("a counted its own %d uses as another server's", n)
	}
	if n := hitsB.between("pin:2", now.Add(-time.Minute), now.Add(time.Second)); n != 0 {
		t.Fatalf("another key has %d uses", n)
	}
	hitsB.mu.Lock()
	for key := range hitsB.elsewhere {
		if strings.Contains(key, "pin") {
			t.Fatalf("the key %q went out readable", key)
		}
	}
	hitsB.mu.Unlock()

	now = now.Add(61 * time.Second)
	if n := seen(time.Minute); n != 0 {
		t.Fatalf("%d uses still count after their minute", n)
	}
	now = now.Add(time.Minute)
	hitsB.forgetOld()
	if len(hitsB.elsewhere) != 0 {
		t.Fatal("old uses are kept")
	}
}
