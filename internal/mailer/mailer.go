package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	To      string
	Subject string
	HTML    string
}

type Sender interface {
	Send(ctx context.Context, msg Message) error
}

type ResendSender struct {
	apiKey     string
	from       string
	httpClient *http.Client
	logger     *slog.Logger
}

func NewSender(resendAPIKey, fromAddress string, logger *slog.Logger) Sender {
	if strings.TrimSpace(fromAddress) == "" {
		fromAddress = "AduragbemeeSings <noreply@aduragbemeesings.com>"
	}
	return &ResendSender{
		apiKey:     strings.TrimSpace(resendAPIKey),
		from:       fromAddress,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		logger:     logger,
	}
}

func (s *ResendSender) Send(ctx context.Context, msg Message) error {
	// In local/dev when RESEND_API_KEY is unset, log the email cleanly instead of failing.
	if s.apiKey == "" {
		s.logger.Info("mailer (dev dry-run): email dispatched", "to", msg.To, "subject", msg.Subject)
		return nil
	}

	payload := map[string]any{
		"from":    s.from,
		"to":      []string{msg.To},
		"subject": msg.Subject,
		"html":    msg.HTML,
	}
	raw, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("resend request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("resend api error (%d): %s", resp.StatusCode, string(body))
	}
	return nil
}

func BookingConfirmationHTML(fullName, refCode, inquiryType string) string {
	return fmt.Sprintf(
		`<h2>Thank you, %s</h2><p>We have received your <strong>%s</strong> inquiry for <strong>AduragbemeeSings</strong>.</p><p>Reference Code: <code>%s</code></p><p>Our management team will review and respond within 24–48 hours.</p>`,
		html.EscapeString(fullName), html.EscapeString(inquiryType), html.EscapeString(refCode),
	)
}

func OrderReceiptHTML(customerName, orderNumber, currency string, totalCents int64) string {
	amount := fmt.Sprintf("%.2f %s", float64(totalCents)/100.0, strings.ToUpper(currency))
	return fmt.Sprintf(
		`<h2>Order Confirmed — %s</h2><p>Hi %s,</p><p>Thank you for supporting <strong>AduragbemeeSings</strong>! Your order <strong>%s</strong> totaling <strong>%s</strong> has been received.</p>`,
		html.EscapeString(orderNumber), html.EscapeString(customerName), html.EscapeString(orderNumber), html.EscapeString(amount),
	)
}

func FanWelcomeHTML(fullName string) string {
	name := strings.TrimSpace(fullName)
	if name == "" {
		name = "Friend"
	}
	return fmt.Sprintf(
		`<h2>Welcome to the AduragbemeeSings Inner Circle, %s!</h2><p>You're officially subscribed for early access to new releases, tour announcements, and exclusive merch drops.</p>`,
		html.EscapeString(name),
	)
}
