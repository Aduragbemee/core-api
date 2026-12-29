package mailer

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
)

func TestTemplatesEscapeHTML(t *testing.T) {
	out := BookingConfirmationHTML(`<script>alert(1)</script>`, "ADU-123", "booking")
	if strings.Contains(out, "<script>") {
		t.Fatalf("expected HTML escaping in booking confirmation template, got: %s", out)
	}
}

func TestResendSender_DevDryRun(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sender := NewSender("", "", logger)
	if err := sender.Send(context.Background(), Message{
		To:      "fan@example.com",
		Subject: "Test",
		HTML:    "<p>Hello</p>",
	}); err != nil {
		t.Fatalf("expected dry-run send to succeed, got %v", err)
	}
}
