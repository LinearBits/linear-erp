package http

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func waitWSHubReady(t *testing.T, hub *WSHub, client *WSClient) {
	t.Helper()
	require.Eventually(t, func() bool {
		hub.BroadcastToTenant(client.tenantID, "", WSMessage{Type: "hub-ready-probe", Timestamp: time.Now()})
		select {
		case <-client.send:
			return true
		default:
			return false
		}
	}, 2*time.Second, 10*time.Millisecond)
}

func waitWSClientUnregistered(t *testing.T, client *WSClient) {
	t.Helper()
	require.Eventually(t, func() bool {
		_, ok := <-client.send
		return !ok
	}, time.Second, 5*time.Millisecond)
}

func TestWSHub_RegisterAndUnregister(t *testing.T) {
	hub := NewWSHub()
	ctx := context.Background()
	go hub.Run(ctx)

	client := &WSClient{
		hub:       hub,
		tenantID:  "tenant-1",
		companyID: "company-1",
		userID:    "user-1",
		send:      make(chan []byte, 256),
		done:      make(chan struct{}),
	}

	hub.register <- client
	waitWSHubReady(t, hub, client)

	hub.unregister <- client
	waitWSClientUnregistered(t, client)
}

func TestWSHub_BroadcastToTenant(t *testing.T) {
	hub := NewWSHub()
	ctx := context.Background()
	go hub.Run(ctx)

	clientA := &WSClient{
		hub:       hub,
		tenantID:  "tenant-A",
		companyID: "company-1",
		userID:    "user-1",
		send:      make(chan []byte, 256),
		done:      make(chan struct{}),
	}
	clientB := &WSClient{
		hub:       hub,
		tenantID:  "tenant-B",
		companyID: "company-1",
		userID:    "user-1",
		send:      make(chan []byte, 256),
		done:      make(chan struct{}),
	}

	hub.register <- clientA
	hub.register <- clientB
	waitWSHubReady(t, hub, clientA)

	hub.BroadcastToTenant("tenant-A", "", WSMessage{Type: "test", Timestamp: time.Now()})

	require.Eventually(t, func() bool {
		select {
		case data := <-clientA.send:
			var msg WSMessage
			if err := json.Unmarshal(data, &msg); err != nil {
				return false
			}
			return msg.Type == "test"
		default:
			return false
		}
	}, time.Second, 5*time.Millisecond)

	select {
	case <-clientB.send:
		t.Error("clientB should not have received the broadcast (wrong tenant)")
	default:
	}

	hub.unregister <- clientA
	hub.unregister <- clientB
	waitWSClientUnregistered(t, clientA)
}

func TestWSHub_BroadcastEntityEvent(t *testing.T) {
	hub := NewWSHub()
	ctx := context.Background()
	go hub.Run(ctx)

	client := &WSClient{
		hub:       hub,
		tenantID:  "tenant-1",
		companyID: "company-1",
		userID:    "user-1",
		send:      make(chan []byte, 256),
		done:      make(chan struct{}),
	}

	hub.register <- client
	waitWSHubReady(t, hub, client)

	hub.BroadcastEntityEvent("tenant-1", "company-1", "products", "created", "prod-123")

	require.Eventually(t, func() bool {
		select {
		case data := <-client.send:
			var msg WSMessage
			if err := json.Unmarshal(data, &msg); err != nil {
				return false
			}
			if msg.Type != "entity_change" {
				return false
			}
			dataMap, ok := msg.Data.(map[string]any)
			if !ok {
				return false
			}
			return dataMap["entity_name"] == "products" &&
				dataMap["action"] == "created" &&
				dataMap["entity_id"] == "prod-123"
		default:
			return false
		}
	}, time.Second, 5*time.Millisecond)

	hub.unregister <- client
	waitWSClientUnregistered(t, client)
}

func TestWSHub_MultipleClients(t *testing.T) {
	hub := NewWSHub()
	ctx := context.Background()
	go hub.Run(ctx)

	clients := make([]*WSClient, 3)
	for i := range clients {
		clients[i] = &WSClient{
			hub:       hub,
			tenantID:  "tenant-1",
			companyID: "company-1",
			userID:    "user-1",
			send:      make(chan []byte, 256),
			done:      make(chan struct{}),
		}
		hub.register <- clients[i]
	}
	for _, client := range clients {
		waitWSHubReady(t, hub, client)
	}

	hub.BroadcastToTenant("tenant-1", "company-1", WSMessage{Type: "broadcast-test", Timestamp: time.Now()})

	for i, c := range clients {
		i, c := i, c
		require.Eventually(t, func() bool {
			select {
			case data := <-c.send:
				var msg WSMessage
				if err := json.Unmarshal(data, &msg); err != nil {
					return false
				}
				return msg.Type == "broadcast-test"
			default:
				return false
			}
		}, time.Second, 5*time.Millisecond, "client %d did not receive broadcast", i)
	}

	for _, c := range clients {
		hub.unregister <- c
	}
	waitWSClientUnregistered(t, clients[0])
}

func TestWSHub_BroadcastMarshalFailed_LogsEveryAttempt(t *testing.T) {
	logging.ConfigureErrorLogBurstEvery(10)
	t.Cleanup(func() { logging.ConfigureErrorLogBurstEvery(1) })

	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	hub := NewWSHub()
	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)
	t.Cleanup(cancel)

	bad := WSMessage{Type: "unmarshalable", Data: make(chan int), Timestamp: time.Now()}
	const n = 4
	for i := 0; i < n; i++ {
		hub.BroadcastToTenant("tenant-Z", "", bad)
	}
	got := strings.Count(buf.String(), `"event":"ws.broadcast.marshal_failed"`)
	if got != n {
		t.Fatalf("expected %d marshal failure logs, got %d: %s", n, got, buf.String())
	}
}

func TestWSHub_DisconnectTenantAndUser(t *testing.T) {
	hub := NewWSHub()
	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)
	t.Cleanup(cancel)

	cA1 := &WSClient{hub: hub, tenantID: "tenant-A", userID: "user-1", send: make(chan []byte, 8), done: make(chan struct{})}
	cA2 := &WSClient{hub: hub, tenantID: "tenant-A", userID: "user-2", send: make(chan []byte, 8), done: make(chan struct{})}
	cB1 := &WSClient{hub: hub, tenantID: "tenant-B", userID: "user-1", send: make(chan []byte, 8), done: make(chan struct{})}

	hub.register <- cA1
	hub.register <- cA2
	hub.register <- cB1
	waitWSHubReady(t, hub, cA1)
	waitWSHubReady(t, hub, cA2)
	waitWSHubReady(t, hub, cB1)

	if n := hub.DisconnectUser("user-1"); n != 2 {
		t.Fatalf("DisconnectUser(user-1) = %d, want 2", n)
	}
	waitWSClientUnregistered(t, cA1)
	waitWSClientUnregistered(t, cB1)

	// cA2 must still be connected and receive broadcasts until DisconnectTenant.
	hub.BroadcastToTenant("tenant-A", "", WSMessage{Type: "still-alive", Timestamp: time.Now()})
	require.Eventually(t, func() bool {
		select {
		case <-cA2.send:
			return true
		default:
			return false
		}
	}, time.Second, 5*time.Millisecond)

	if n := hub.DisconnectTenant("tenant-A"); n != 1 {
		t.Fatalf("DisconnectTenant(tenant-A) = %d, want 1", n)
	}
	waitWSClientUnregistered(t, cA2)
}
