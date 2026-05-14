// Package paymenku is a thin client for paymenku.com REST API and a verifier
// for inbound webhooks (HMAC-SHA256).
package paymenku

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// Client wraps HTTP calls to paymenku.com.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// New ...
func New(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL: baseURL,
		APIKey:  apiKey,
		HTTP:    &http.Client{Timeout: 20 * time.Second},
	}
}

// Channel describes a single payment channel from /payment-channels.
type Channel struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	TypeLabel   string `json:"type_label"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Fee         struct {
		Flat    float64 `json:"flat"`
		Percent float64 `json:"percent"`
		Display string  `json:"display"`
	} `json:"fee"`
}

// Channels groups channels by type.
type Channels struct {
	VA      []Channel `json:"va"`
	Ewallet []Channel `json:"ewallet"`
	QRIS    []Channel `json:"qris"`
}

// GetChannels fetches the list of payment channels.
func (c *Client) GetChannels(ctx context.Context) (*Channels, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/payment-channels", nil)
	c.setAuth(req)
	body, err := c.do(req)
	if err != nil {
		return nil, err
	}
	var env struct {
		Status string   `json:"status"`
		Data   Channels `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decode channels: %w", err)
	}
	return &env.Data, nil
}

// CreateTransactionRequest payload.
type CreateTransactionRequest struct {
	ReferenceID   string `json:"reference_id"`
	Amount        int64  `json:"amount"`
	CustomerName  string `json:"customer_name"`
	CustomerEmail string `json:"customer_email"`
	CustomerPhone string `json:"customer_phone,omitempty"`
	ChannelCode   string `json:"channel_code"`
	ReturnURL     string `json:"return_url,omitempty"`
}

// CreateTransactionResponse mirrors paymenku's data envelope.
type CreateTransactionResponse struct {
	TrxID       string          `json:"trx_id"`
	Amount      string          `json:"amount"`
	Status      string          `json:"status"`
	PayURL      string          `json:"pay_url"`
	PaymentInfo json.RawMessage `json:"payment_info"`
}

// CreateTransaction calls POST /transaction/create.
func (c *Client) CreateTransaction(ctx context.Context, in *CreateTransactionRequest) (*CreateTransactionResponse, error) {
	buf, _ := json.Marshal(in)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/transaction/create", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	c.setAuth(req)
	body, err := c.do(req)
	if err != nil {
		return nil, err
	}
	var env struct {
		Status  string                    `json:"status"`
		Message string                    `json:"message"`
		Data    CreateTransactionResponse `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decode create: %w", err)
	}
	if env.Status != "success" {
		return nil, fmt.Errorf("paymenku: %s", env.Message)
	}
	return &env.Data, nil
}

// CheckStatus calls GET /check-status/{order_id}.
func (c *Client) CheckStatus(ctx context.Context, orderID string) (json.RawMessage, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/check-status/"+orderID, nil)
	c.setAuth(req)
	return c.do(req)
}

func (c *Client) setAuth(req *http.Request) {
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	req.Header.Set("Accept", "application/json")
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return body, fmt.Errorf("paymenku: %s: %s", resp.Status, string(body))
	}
	return body, nil
}

// ----- webhook verification -----

// VerifySignature checks the inbound webhook signature.
//
// Paymenku formula:
//
//	HMAC-SHA256(timestamp + "." + payload, webhook_secret)  (hex string)
//
// timestampStr is the Unix timestamp from `X-PaymenKu-Timestamp`.
// Drift is rejected if more than maxDrift (per AGENTS.md: 5 minutes).
func VerifySignature(secret string, timestampStr string, rawBody []byte, sigHex string, maxDrift time.Duration) error {
	if secret == "" {
		return errors.New("webhook secret not configured")
	}
	if timestampStr == "" || sigHex == "" {
		return errors.New("missing signature headers")
	}
	tsInt, err := strconv.ParseInt(timestampStr, 10, 64)
	if err != nil {
		return fmt.Errorf("bad timestamp: %w", err)
	}
	now := time.Now().UTC().Unix()
	drift := now - tsInt
	if drift < 0 {
		drift = -drift
	}
	if time.Duration(drift)*time.Second > maxDrift {
		return fmt.Errorf("timestamp drift %ds exceeds %s", drift, maxDrift)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestampStr))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	got, err := hex.DecodeString(sigHex)
	if err != nil {
		return fmt.Errorf("bad signature hex: %w", err)
	}
	expectedB, _ := hex.DecodeString(expected)
	if !hmac.Equal(expectedB, got) {
		return errors.New("signature mismatch")
	}
	return nil
}
