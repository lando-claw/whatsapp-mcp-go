package whatsapp

import (
	"context"
	"fmt"
	"os"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store/sqlstore"
	waLog "go.mau.fi/whatsmeow/util/log"
)

type Client struct {
	WAClient     *whatsmeow.Client
	Container    *sqlstore.Container
	messageStore *MessageStore
	WebhookURLs  []string
	InboxPath    string
}

func NewClient(dbPath string, webhookURLs []string, inboxPath string) (*Client, error) {
	ctx := context.Background()
	dbLog := waLog.Stdout("Database", "DEBUG", true)
	container, err := sqlstore.New(ctx, "sqlite3", fmt.Sprintf("file:%s?_foreign_keys=on", dbPath), dbLog)
	if err != nil {
		return nil, err
	}

	deviceRes, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, err
	}

	clientLog := waLog.Stdout("Client", "DEBUG", true)
	client := whatsmeow.NewClient(deviceRes, clientLog)

	// Message store holds up to 10000 messages (NOT marked as read)
	msgStore := NewMessageStore(10000)

	return &Client{
		WAClient:     client,
		Container:    container,
		messageStore: msgStore,
		WebhookURLs:  webhookURLs,
		InboxPath:    inboxPath,
	}, nil
}

func (c *Client) Connect() error {
	ctx := context.Background()
	if c.WAClient.Store.ID == nil {
		// No ID stored, new login
		qrChan, _ := c.WAClient.GetQRChannel(ctx)
		err := c.WAClient.Connect()
		if err != nil {
			return err
		}
		for evt := range qrChan {
			if evt.Event == "code" {
				qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
				fmt.Println("QR code:", evt.Code)
			} else {
				fmt.Println("Login event:", evt.Event)
			}
		}
	} else {
		// Already logged in, just connect
		err := c.WAClient.Connect()
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) Disconnect() {
	c.WAClient.Disconnect()
}
