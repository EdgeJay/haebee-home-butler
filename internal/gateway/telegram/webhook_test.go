package telegram

import (
	"testing"

	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
)

func TestBuildInboundMessage(t *testing.T) {
	rawPayload := []byte(`{"update_id":1}`)

	t.Run("nil message returns error", func(t *testing.T) {
		update := telegramUpdate{UpdateID: 1, Message: nil}
		_, err := buildInboundMessage(update, rawPayload)
		if err == nil {
			t.Fatal("expected error for nil message, got nil")
		}
	})

	t.Run("nil from returns error", func(t *testing.T) {
		update := telegramUpdate{
			UpdateID: 2,
			Message: &telegramMessage{
				MessageID: 10,
				From:      nil,
				Chat:      &telegramChat{ID: 99},
				Text:      "hello",
			},
		}
		_, err := buildInboundMessage(update, rawPayload)
		if err == nil {
			t.Fatal("expected error for nil from, got nil")
		}
	})

	t.Run("zero sender ID returns error", func(t *testing.T) {
		update := telegramUpdate{
			UpdateID: 3,
			Message: &telegramMessage{
				MessageID: 11,
				From:      &telegramUser{ID: 0, FirstName: "Alice"},
				Chat:      &telegramChat{ID: 99},
				Text:      "hello",
			},
		}
		_, err := buildInboundMessage(update, rawPayload)
		if err == nil {
			t.Fatal("expected error for zero sender ID, got nil")
		}
	})

	t.Run("text message sets MessageTypeText", func(t *testing.T) {
		update := telegramUpdate{
			UpdateID: 4,
			Message: &telegramMessage{
				MessageID: 12,
				From:      &telegramUser{ID: 42, FirstName: "Alice"},
				Chat:      &telegramChat{ID: 99},
				Text:      "hello world",
			},
		}
		msg, err := buildInboundMessage(update, rawPayload)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if msg.MessageType != gateway.MessageTypeText {
			t.Errorf("MessageType: want %q, got %q", gateway.MessageTypeText, msg.MessageType)
		}
		if msg.Text != "hello world" {
			t.Errorf("Text: want %q, got %q", "hello world", msg.Text)
		}
	})

	t.Run("empty text sets MessageTypeUnsupported", func(t *testing.T) {
		update := telegramUpdate{
			UpdateID: 5,
			Message: &telegramMessage{
				MessageID: 13,
				From:      &telegramUser{ID: 42, FirstName: "Alice"},
				Chat:      &telegramChat{ID: 99},
				Text:      "",
			},
		}
		msg, err := buildInboundMessage(update, rawPayload)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if msg.MessageType != gateway.MessageTypeUnsupported {
			t.Errorf("MessageType: want %q, got %q", gateway.MessageTypeUnsupported, msg.MessageType)
		}
	})

	t.Run("sender name with first and last name", func(t *testing.T) {
		update := telegramUpdate{
			UpdateID: 6,
			Message: &telegramMessage{
				MessageID: 14,
				From:      &telegramUser{ID: 42, FirstName: "Alice", LastName: "Smith"},
				Chat:      &telegramChat{ID: 99},
				Text:      "hi",
			},
		}
		msg, err := buildInboundMessage(update, rawPayload)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if msg.SenderName != "Alice Smith" {
			t.Errorf("SenderName: want %q, got %q", "Alice Smith", msg.SenderName)
		}
	})

	t.Run("sender name with first name only", func(t *testing.T) {
		update := telegramUpdate{
			UpdateID: 7,
			Message: &telegramMessage{
				MessageID: 15,
				From:      &telegramUser{ID: 42, FirstName: "Alice"},
				Chat:      &telegramChat{ID: 99},
				Text:      "hi",
			},
		}
		msg, err := buildInboundMessage(update, rawPayload)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if msg.SenderName != "Alice" {
			t.Errorf("SenderName: want %q, got %q", "Alice", msg.SenderName)
		}
	})

	t.Run("fields are mapped correctly", func(t *testing.T) {
		raw := []byte(`{"update_id":8,"message":{}}`)
		update := telegramUpdate{
			UpdateID: 8,
			Message: &telegramMessage{
				MessageID: 16,
				From:      &telegramUser{ID: 99, FirstName: "Bob"},
				Chat:      &telegramChat{ID: 55},
				Text:      "test",
			},
		}
		msg, err := buildInboundMessage(update, raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if msg.ID != "8" {
			t.Errorf("ID: want %q, got %q", "8", msg.ID)
		}
		if msg.ChannelType != "telegram" {
			t.Errorf("ChannelType: want %q, got %q", "telegram", msg.ChannelType)
		}
		if msg.SenderID != "99" {
			t.Errorf("SenderID: want %q, got %q", "99", msg.SenderID)
		}
		if string(msg.RawPayload) != string(raw) {
			t.Errorf("RawPayload: want %q, got %q", raw, msg.RawPayload)
		}
		if msg.ReceivedAt.IsZero() {
			t.Error("ReceivedAt should not be zero")
		}
	})
}
