package whatsapp

import (
"os"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.mau.fi/whatsmeow/types/events"
)

// EventHandler handles WhatsApp events
// IMPORTANT: We intentionally do NOT mark messages as read to keep them unread on the phone
func (c *Client) EventHandler(evt interface{}) {
	switch v := evt.(type) {
	case *events.Message:
		sender := v.Info.Sender.String()
		chatJID := v.Info.Chat.String()
		msg := v.Message.GetConversation()

		if msg != "" {
			// Store message WITHOUT marking as read
			// This keeps messages unread on the primary phone
			storedMsg := Message{
				ID:        v.Info.ID,
				ChatJID:   chatJID,
				Sender:    sender,
				Content:   msg,
				Timestamp: v.Info.Timestamp,
				FromMe:    v.Info.IsFromMe,
			}
			c.StoreMessage(storedMsg)

			// Write to local inbox file (fire-and-forget)
			go c.writeToInbox(storedMsg)

			// Send webhooks (fire-and-forget)
			go c.sendWebhooks(storedMsg)

			direction := "←"
			if v.Info.IsFromMe {
				direction = "→"
			}
			fmt.Printf("[WA-MCP] %s %s: %s\n", direction, sender, truncate(msg, 50))
		}
	case *events.Connected:
		fmt.Println("[WA-MCP] Connected to WhatsApp")
	case *events.LoggedOut:
		fmt.Println("[WA-MCP] Logged out from WhatsApp")
	case *events.StreamReplaced:
		fmt.Println("[WA-MCP] Stream replaced - another session started")
	}
}

func (c *Client) sendWebhooks(msg Message) {
	if len(c.WebhookURLs) == 0 {
		return
	}

	payload := map[string]interface{}{
		"sender":    msg.Sender,
		"content":   msg.Content,
		"timestamp": msg.Timestamp.Format(time.RFC3339),
		"jid":       msg.ChatJID,
		"from_me":   msg.FromMe,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		fmt.Printf("[WA-MCP] Failed to marshal webhook payload: %v\n", err)
		return
	}

	for _, url := range c.WebhookURLs {
		go func(webhookURL string) {
			resp, err := http.Post(webhookURL, "application/json", bytes.NewBuffer(data))
			if err != nil {
				fmt.Printf("[WA-MCP] Failed to send webhook to %s: %v\n", webhookURL, err)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				fmt.Printf("[WA-MCP] Webhook to %s returned status %d\n", webhookURL, resp.StatusCode)
			}
		}(url)
	}
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func (c *Client) writeToInbox(msg Message) {
	if c.InboxPath == "" {
		return
	}

	data, err := json.Marshal(msg)
	if err != nil {
		fmt.Printf("[WA-MCP] Failed to marshal inbox message: %v\n", err)
		return
	}

	f, err := os.OpenFile(c.InboxPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("[WA-MCP] Failed to open inbox file: %v\n", err)
		return
	}
	defer f.Close()

	if _, err := f.Write(append(data, '\n')); err != nil {
		fmt.Printf("[WA-MCP] Failed to write to inbox file: %v\n", err)
	}
}
