package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
)

// Envelope is published over Redis Pub/Sub and fanned out to matching tenant-scoped WebSocket clients.
type Envelope struct {
	Type             string          `json:"type"`
	AcademyID        uuid.UUID       `json:"academy_id"`
	ConversationID   uuid.UUID       `json:"conversation_id"`
	BroadcastAcademy bool            `json:"broadcast_academy,omitempty"`
	RecipientUserIDs []uuid.UUID     `json:"recipient_user_ids,omitempty"`
	Payload          json.RawMessage `json:"payload"`
}

type Client struct {
	hub       *Hub
	academyID uuid.UUID
	userID    uuid.UUID
	conn      *websocket.Conn
	send      chan []byte
}

// Hub manages tenant-scoped WebSocket connections and bridges instances via Redis Pub/Sub.
type Hub struct {
	redis         *redis.Client
	channelPrefix string
	logger        *slog.Logger

	mu      sync.RWMutex
	clients map[uuid.UUID]map[uuid.UUID]map[*Client]struct{}

	cancelSub context.CancelFunc
	subDone   chan struct{}
	ready     chan struct{}
}

func NewHub(redisClient *redis.Client, channelPrefix string, logger *slog.Logger) *Hub {
	if channelPrefix == "" {
		channelPrefix = "etkan:chat:"
	}
	h := &Hub{
		redis:         redisClient,
		channelPrefix: channelPrefix,
		logger:        logger,
		clients:       make(map[uuid.UUID]map[uuid.UUID]map[*Client]struct{}),
		ready:         make(chan struct{}),
	}
	if redisClient != nil {
		ctx, cancel := context.WithCancel(context.Background())
		h.cancelSub = cancel
		h.subDone = make(chan struct{})
		go h.runRedisSubscriber(ctx)
		<-h.ready
	} else {
		close(h.ready)
	}
	return h
}

func (h *Hub) Close() {
	if h.cancelSub != nil {
		h.cancelSub()
		<-h.subDone
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, users := range h.clients {
		for _, set := range users {
			for c := range set {
				close(c.send)
				_ = c.conn.Close()
			}
		}
	}
	h.clients = make(map[uuid.UUID]map[uuid.UUID]map[*Client]struct{})
}

func (h *Hub) Register(academyID, userID uuid.UUID, conn *websocket.Conn) *Client {
	c := &Client{
		hub:       h,
		academyID: academyID,
		userID:    userID,
		conn:      conn,
		send:      make(chan []byte, 64),
	}
	h.mu.Lock()
	if _, ok := h.clients[academyID]; !ok {
		h.clients[academyID] = make(map[uuid.UUID]map[*Client]struct{})
	}
	if _, ok := h.clients[academyID][userID]; !ok {
		h.clients[academyID][userID] = make(map[*Client]struct{})
	}
	h.clients[academyID][userID][c] = struct{}{}
	h.mu.Unlock()

	go c.writePump()
	go c.readPump()
	return c
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	users, ok := h.clients[c.academyID]
	if !ok {
		return
	}
	set, ok := users[c.userID]
	if !ok {
		return
	}
	if _, exists := set[c]; exists {
		delete(set, c)
		close(c.send)
		if len(set) == 0 {
			delete(users, c.userID)
		}
		if len(users) == 0 {
			delete(h.clients, c.academyID)
		}
	}
}

func (h *Hub) Publish(ctx context.Context, env Envelope) error {
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	if h.redis != nil {
		channel := h.channelPrefix + env.AcademyID.String()
		return h.redis.Publish(ctx, channel, raw).Err()
	}
	h.dispatch(env)
	return nil
}

func (h *Hub) runRedisSubscriber(ctx context.Context) {
	defer close(h.subDone)
	pubsub := h.redis.PSubscribe(ctx, h.channelPrefix+"*")
	defer func() { _ = pubsub.Close() }()

	// Wait for subscription confirmation so early publishes are never missed.
	if _, err := pubsub.Receive(ctx); err != nil {
		close(h.ready)
		return
	}
	close(h.ready)

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var env Envelope
			if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
				continue
			}
			h.dispatch(env)
		}
	}
}

func (h *Hub) dispatch(env Envelope) {
	wirePayload, err := json.Marshal(struct {
		Type           string          `json:"type"`
		AcademyID      uuid.UUID       `json:"academy_id"`
		ConversationID uuid.UUID       `json:"conversation_id"`
		Payload        json.RawMessage `json:"payload"`
	}{
		Type:           env.Type,
		AcademyID:      env.AcademyID,
		ConversationID: env.ConversationID,
		Payload:        env.Payload,
	})
	if err != nil {
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	academyUsers, ok := h.clients[env.AcademyID]
	if !ok {
		return
	}

	deliverToUser := func(uid uuid.UUID) {
		for c := range academyUsers[uid] {
			select {
			case c.send <- wirePayload:
			default:
				// Drop slow consumer frames instead of blocking fan-out.
			}
		}
	}

	if env.BroadcastAcademy {
		for uid := range academyUsers {
			deliverToUser(uid)
		}
		return
	}
	seen := make(map[uuid.UUID]struct{}, len(env.RecipientUserIDs))
	for _, uid := range env.RecipientUserIDs {
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		deliverToUser(uid)
	}
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister(c)
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(4096)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
