package whatsapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// Message represents a stored message
type Message struct {
	ID        string    `json:"id"`
	ChatJID   string    `json:"chat_jid"`
	Sender    string    `json:"sender"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
	FromMe    bool      `json:"from_me"`
}

// MessageStore holds messages in memory (persist to DB in production)
type MessageStore struct {
	mu       sync.RWMutex
	messages []Message
	maxSize  int
}

func NewMessageStore(maxSize int) *MessageStore {
	return &MessageStore{
		messages: make([]Message, 0),
		maxSize: maxSize,
	}
}

// AddMessage stores a message without marking it as read
func (s *MessageStore) AddMessage(msg Message) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Limit store size
	if len(s.messages) >= s.maxSize {
		s.messages = s.messages[1:]
	}
	s.messages = append(s.messages, msg)
}

// GetMessages returns messages for a chat
func (s *MessageStore) GetMessages(chatJID string, limit int) []Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []Message
	for i := len(s.messages) - 1; i >= 0 && len(result) < limit; i-- {
		if s.messages[i].ChatJID == chatJID {
			result = append(result, s.messages[i])
		}
	}
	// Reverse to get chronological order
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

// SearchMessages searches across all stored messages
func (s *MessageStore) SearchMessages(query string, limit int) []Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []Message
	query = strings.ToLower(query)
	for i := len(s.messages) - 1; i >= 0 && len(result) < limit; i-- {
		if strings.Contains(strings.ToLower(s.messages[i].Content), query) {
			result = append(result, s.messages[i])
		}
	}
	return result
}

// GetAllMessages returns all stored messages
func (s *MessageStore) GetAllMessages(limit int) []Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	start := 0
	if len(s.messages) > limit {
		start = len(s.messages) - limit
	}
	return s.messages[start:]
}

// Update Client to include message store
func (c *Client) StoreMessage(msg Message) {
	if c.messageStore != nil {
		c.messageStore.AddMessage(msg)
	}
}

// ListChats returns recent chats/contacts
func (c *Client) ListChats(ctx context.Context, limit int) (string, error) {
	if limit <= 0 {
		limit = 20
	}

	contacts, err := c.WAClient.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get contacts: %w", err)
	}

	chats := make([]map[string]interface{}, 0, len(contacts))
	for jid, contact := range contacts {
		name := contact.FullName
		if name == "" {
			name = contact.PushName
		}
		if name == "" {
			name = jid.String()
		}

		// Count stored messages for this chat
		msgCount := 0
		if c.messageStore != nil {
			msgs := c.messageStore.GetMessages(jid.String(), 1000)
			msgCount = len(msgs)
		}

		chats = append(chats, map[string]interface{}{
			"jid":          jid.String(),
			"name":         name,
			"stored_msgs":  msgCount,
		})

		if len(chats) >= limit {
			break
		}
	}

	result, err := json.MarshalIndent(map[string]interface{}{
		"total": len(chats),
		"chats": chats,
		"note":  "Messages are NOT marked as read on your phone",
	}, "", "  ")
	return string(result), err
}

// GetMessages returns stored messages from a chat
// IMPORTANT: Does NOT mark messages as read on the primary device
func (c *Client) GetMessages(ctx context.Context, jidStr string, limit int) (string, error) {
	if limit <= 0 {
		limit = 50
	}

	jid, err := types.ParseJID(jidStr)
	if err != nil {
		return "", fmt.Errorf("invalid JID: %w", err)
	}

	contact, err := c.WAClient.Store.Contacts.GetContact(ctx, jid)
	if err != nil {
		return "", fmt.Errorf("failed to get contact: %w", err)
	}

	name := contact.FullName
	if name == "" {
		name = contact.PushName
	}
	if name == "" {
		name = jid.String()
	}

	// Get stored messages (not marked as read)
	var messages []Message
	if c.messageStore != nil {
		messages = c.messageStore.GetMessages(jid.String(), limit)
	}

	msgData := make([]map[string]interface{}, 0, len(messages))
	for _, m := range messages {
		msgData = append(msgData, map[string]interface{}{
			"sender":    m.Sender,
			"content":   m.Content,
			"timestamp": m.Timestamp.Format(time.RFC3339),
			"from_me":   m.FromMe,
		})
	}

	result, err := json.MarshalIndent(map[string]interface{}{
		"jid":      jid.String(),
		"name":     name,
		"total":    len(msgData),
		"messages": msgData,
		"note":     "Messages are NOT marked as read on your phone",
	}, "", "  ")
	return string(result), err
}

// SearchMessages searches across stored messages
func (c *Client) SearchMessages(ctx context.Context, query string, limit int) (string, error) {
	if limit <= 0 {
		limit = 20
	}

	var results []Message
	if c.messageStore != nil {
		results = c.messageStore.SearchMessages(query, limit)
	}

	msgData := make([]map[string]interface{}, 0, len(results))
	for _, m := range results {
		msgData = append(msgData, map[string]interface{}{
			"chat_jid":  m.ChatJID,
			"sender":    m.Sender,
			"content":   m.Content,
			"timestamp": m.Timestamp.Format(time.RFC3339),
		})
	}

	result, err := json.MarshalIndent(map[string]interface{}{
		"query":   query,
		"total":   len(msgData),
		"results": msgData,
		"note":    "Search does not mark messages as read",
	}, "", "  ")
	return string(result), err
}

// GetContact returns contact info
func (c *Client) GetContact(ctx context.Context, jidStr string) (string, error) {
	jid, err := types.ParseJID(jidStr)
	if err != nil {
		return "", fmt.Errorf("invalid JID: %w", err)
	}

	contact, err := c.WAClient.Store.Contacts.GetContact(ctx, jid)
	if err != nil {
		return "", fmt.Errorf("failed to get contact: %w", err)
	}

	userInfo, err := c.WAClient.GetUserInfo(ctx, []types.JID{jid})
	if err != nil {
		userInfo = nil
	}

	result := map[string]interface{}{
		"jid":       jid.String(),
		"full_name": contact.FullName,
		"push_name": contact.PushName,
	}

	if userInfo != nil {
		if info, ok := userInfo[jid]; ok {
			result["status"] = info.Status
			result["devices"] = len(info.Devices)
		}
	}

	data, err := json.MarshalIndent(result, "", "  ")
	return string(data), err
}

// parseJID parses a JID string
func parseJID(s string) (types.JID, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "@") {
		s = s + "@s.whatsapp.net"
	}
	return types.ParseJID(s)
}
