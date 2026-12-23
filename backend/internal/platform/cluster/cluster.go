// Package cluster carries short messages between the server processes that work
// on one database: a change made through one of them has to reach the people
// connected to the others. PostgreSQL LISTEN/NOTIFY carries them, or Redis when
// it is configured.
//
// A message is a hint, not a record. One sent while a process has lost its
// connection is not repeated; OnGap says that some may be missing.
package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	defaultHelloEvery = 20 * time.Second
	// A process that missed this many greetings is gone.
	missedHellos   = 3
	reconnectAfter = 3 * time.Second
	// Until the others had time to answer the first greeting they may be there.
	settleTime  = 5 * time.Second
	sendTimeout = 2 * time.Second

	queueSize = 2048
	batchSize = 64
	// PostgreSQL carries under 8000 bytes in one notification.
	maxMessage = 7900
	// MaxPayload is what a sender that splits its data may put in one message.
	MaxPayload = 7000

	helloChannel = "hello"
	helloNew     = "new"
	helloHere    = "here"
	helloGone    = "gone"
	helloMissed  = "missed"
)

// transport sends to every process, this one included, and receives.
type transport interface {
	send(ctx context.Context, messages []string) error
	// receive blocks until the connection is lost, ctx ends or nothing arrived
	// for silence. It calls ready once it receives.
	receive(ctx context.Context, silence time.Duration, ready func(), deliver func(message string)) error
}

// Handler gets what another process published; payload is its JSON.
type Handler func(from string, payload []byte)

// Bus is this process's connection to the others. A nil Bus is a server that
// is alone: it sends nothing and has no peers.
type Bus struct {
	id         string
	transport  transport
	helloEvery time.Duration
	started    time.Time
	queue      chan string

	mu       sync.RWMutex
	handlers map[string][]Handler
	onJoin   []func()
	onLeave  []func(peer string)
	onGap    []func()
	peers    map[string]time.Time
	heard    bool // from another process, on this connection
	stopped  bool
	dropped  bool // a message was lost, and the others do not know yet
	// Until then a process not known yet may have spoken while this one, alone
	// as far as it knew, had no connection.
	unsureUntil time.Time
}

type envelope struct {
	From    string          `json:"f"`
	Channel string          `json:"c"`
	Payload json.RawMessage `json:"p"`
}

// New connects through Redis when rdb is set, else through pool's database. It
// returns nil when there is neither.
func New(rdb *redis.Client, pool *pgxpool.Pool) *Bus {
	switch {
	case rdb != nil:
		return newBus(redisTransport{rdb}, defaultHelloEvery)
	case pool != nil:
		return newBus(postgresTransport{pool}, defaultHelloEvery)
	default:
		return nil
	}
}

func newBus(t transport, helloEvery time.Duration) *Bus {
	return &Bus{
		id: uuid.NewString()[:13], transport: t, helloEvery: helloEvery, started: time.Now(),
		queue: make(chan string, queueSize), handlers: map[string][]Handler{}, peers: map[string]time.Time{},
	}
}

// Handle runs fn for every message another process publishes on channel. It
// must not block. Register before Run.
func (b *Bus) Handle(channel string, fn Handler) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[channel] = append(b.handlers[channel], fn)
}

// HandleText is Handle for a channel that carries one text, not an empty one.
func (b *Bus) HandleText(channel string, fn func(text string)) {
	b.Handle(channel, func(_ string, payload []byte) {
		var text string
		if json.Unmarshal(payload, &text) == nil && text != "" {
			fn(text)
		}
	})
}

// OnJoin runs fn when another process appears.
func (b *Bus) OnJoin(fn func()) {
	if b != nil {
		b.mu.Lock()
		b.onJoin = append(b.onJoin, fn)
		b.mu.Unlock()
	}
}

// OnLeave runs fn with the process that stopped or was not heard any more.
func (b *Bus) OnLeave(fn func(peer string)) {
	if b != nil {
		b.mu.Lock()
		b.onLeave = append(b.onLeave, fn)
		b.mu.Unlock()
	}
}

// OnGap runs fn when messages of other processes may have been missed.
func (b *Bus) OnGap(fn func()) {
	if b != nil {
		b.mu.Lock()
		b.onGap = append(b.onGap, fn)
		b.mu.Unlock()
	}
}

// HasPeers reports whether another process may be listening. What only matters
// to others, and is sent again to one that joins, is not sent without one.
func (b *Bus) HasPeers() bool {
	if b == nil {
		return false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.peers) > 0 || time.Since(b.started) < settleTime
}

func (b *Bus) encode(channel string, payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("cluster: encode a payload: %w", err)
	}
	message, err := json.Marshal(envelope{From: b.id, Channel: channel, Payload: raw})
	if err != nil {
		return "", fmt.Errorf("cluster: encode a message: %w", err)
	}
	if len(message) > maxMessage {
		return "", fmt.Errorf("cluster: a %d byte message on %s is over the limit of %d", len(message), channel, maxMessage)
	}
	return string(message), nil
}

// Publish sends payload to the other processes and reports whether it was
// sent. Call it after the change it announces is committed.
func (b *Bus) Publish(ctx context.Context, channel string, payload any) error {
	if b == nil {
		return nil
	}
	message, err := b.encode(channel, payload)
	if err != nil {
		return err
	}
	return b.transport.send(ctx, []string{message})
}

// Tell is Publish without waiting: a request does not wait for the other
// processes, nor take a second connection while it holds one. Messages keep
// their order.
func (b *Bus) Tell(channel string, payload any) {
	if b == nil {
		return
	}
	message, err := b.encode(channel, payload)
	if err != nil {
		logging.InfraEvent(logging.RootContext("cluster", "tell"), slog.LevelWarn, "cluster.message_refused", logging.ErrorAttr(err))
		return
	}
	b.mu.RLock()
	stopped := b.stopped
	b.mu.RUnlock()
	if stopped {
		// Requests still finish while the server stops, and sign-outs count.
		b.sendNow([]string{message})
		return
	}
	select {
	case b.queue <- message:
	default:
		b.lost()
	}
}

func (b *Bus) lost() {
	b.mu.Lock()
	b.dropped = true
	b.mu.Unlock()
}

// announceLost tells the others that a message to them was lost, and reports
// whether one was.
func (b *Bus) announceLost() bool {
	b.mu.Lock()
	dropped := b.dropped
	b.dropped = false
	b.mu.Unlock()
	if dropped {
		b.greet(helloMissed)
	}
	return dropped
}

func (b *Bus) sendNow(messages []string) bool {
	ctx, cancel := context.WithTimeout(logging.RootContext("cluster", "send"), sendTimeout)
	defer cancel()
	if err := b.transport.send(ctx, messages); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "cluster.send_failed", slog.Int("messages", len(messages)), logging.ErrorAttr(err))
		return false
	}
	return true
}

func (b *Bus) greet(what string) {
	message, err := b.encode(helloChannel, what)
	if err == nil && !b.sendNow([]string{message}) && what == helloMissed {
		b.lost()
	}
}

// Run sends and receives until ctx ends, and reconnects when the connection is
// lost. It returns once the others were told this process stopped.
func (b *Bus) Run(ctx context.Context) {
	if b == nil {
		return
	}
	var senders sync.WaitGroup
	safe.GoWG(ctx, &senders, "erp.cluster.send", b.sendQueue)
	safe.GoWG(ctx, &senders, "erp.cluster.hello", b.keepGreeting)
	again := false
	for ctx.Err() == nil {
		err := b.transport.receive(ctx, missedHellos*b.helloEvery, func() { b.connected(again); again = true }, b.deliver)
		if ctx.Err() != nil {
			break
		}
		logging.InfraEvent(ctx, slog.LevelWarn, "cluster.connection_lost", logging.ErrorAttr(err))
		_ = safe.SleepContext(ctx, reconnectAfter)
	}
	senders.Wait()
	b.greet(helloGone)
}

func (b *Bus) sendQueue(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			b.mu.Lock()
			b.stopped = true
			b.mu.Unlock()
			for len(b.queue) > 0 {
				b.sendNow(b.takeBatch(<-b.queue))
			}
			return
		case first := <-b.queue:
			if !b.sendNow(b.takeBatch(first)) {
				b.lost()
			}
			if len(b.queue) == 0 {
				b.announceLost()
			}
		}
	}
}

func (b *Bus) takeBatch(first string) []string {
	batch := []string{first}
	for len(batch) < batchSize {
		select {
		case next := <-b.queue:
			batch = append(batch, next)
		default:
			return batch
		}
	}
	return batch
}

func (b *Bus) connected(again bool) {
	b.mu.Lock()
	missed := b.heard
	b.heard = false
	if !missed && (again || time.Since(b.started) > settleTime) {
		b.unsureUntil = time.Now().Add(missedHellos * b.helloEvery)
	}
	b.mu.Unlock()
	b.greet(helloNew)
	if missed {
		b.runGap()
	}
}

func (b *Bus) runGap() {
	b.mu.RLock()
	fns := append([]func(){}, b.onGap...)
	b.mu.RUnlock()
	for _, fn := range fns {
		guard("gap", fn)
	}
}

// keepGreeting tells the others this process is there and forgets those that
// stopped saying so.
func (b *Bus) keepGreeting(ctx context.Context) {
	ticker := time.NewTicker(b.helloEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !b.announceLost() {
				b.greet(helloHere)
			}
			oldest := time.Now().Add(-missedHellos * b.helloEvery)
			b.mu.RLock()
			var gone []string
			for peer, seen := range b.peers {
				if seen.Before(oldest) {
					gone = append(gone, peer)
				}
			}
			b.mu.RUnlock()
			for _, peer := range gone {
				b.forget(peer)
			}
		}
	}
}

func (b *Bus) deliver(message string) {
	var m envelope
	if err := json.Unmarshal([]byte(message), &m); err != nil || m.From == "" || m.From == b.id {
		return
	}
	hello := ""
	if m.Channel == helloChannel {
		_ = json.Unmarshal(m.Payload, &hello)
	}
	if hello == helloGone {
		b.forget(m.From)
		return
	}
	b.mu.Lock()
	_, known := b.peers[m.From]
	b.peers[m.From] = time.Now()
	b.heard = true
	missed := hello == helloMissed || (!known && time.Now().Before(b.unsureUntil))
	if missed {
		b.unsureUntil = time.Time{}
	}
	handlers := append([]Handler{}, b.handlers[m.Channel]...)
	joined := append([]func(){}, b.onJoin...)
	b.mu.Unlock()
	if hello == helloNew {
		// It cannot know this process until this process says something.
		safe.GoFunc("erp.cluster.answer", func() { b.greet(helloHere) })
	}
	if missed {
		b.runGap()
	}
	if !known || hello == helloNew {
		for _, fn := range joined {
			safe.GoFunc("erp.cluster.joined", fn)
		}
	}
	for _, fn := range handlers {
		guard(m.Channel, func() { fn(m.From, m.Payload) })
	}
}

func (b *Bus) forget(peer string) {
	b.mu.Lock()
	_, known := b.peers[peer]
	delete(b.peers, peer)
	left := append([]func(string){}, b.onLeave...)
	b.mu.Unlock()
	if !known {
		return
	}
	for _, fn := range left {
		guard("leave", func() { fn(peer) })
	}
}

// guard keeps one bad message from ending the connection for all the others.
func guard(what string, fn func()) {
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(logging.RootContext("cluster", what), "cluster.handler_panic", p)
		}
	}()
	fn()
}
