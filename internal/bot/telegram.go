// Package bot is the Telegram frontend over internal/core: a long-polling
// client, a command router and a single-worker queue runner.
package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Update is one Telegram update.
type Update struct {
	UpdateID int64            `json:"update_id"`
	Message  *Message         `json:"message"`
	Callback *CallbackQuery   `json:"callback_query"`
}

// Message is a Telegram message.
type Message struct {
	ID   int    `json:"message_id"`
	From *User  `json:"from"`
	Chat Chat   `json:"chat"`
	Text string `json:"text"`
}

// User is a Telegram user.
type User struct {
	ID       int64  `json:"id"`
	IsBot    bool   `json:"is_bot"`
	Username string `json:"username"`
}

// Chat identifies the conversation.
type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

// CallbackQuery is an inline button press.
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

// Button is one inline keyboard button.
type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data,omitempty"`
}

// Keyboard is an inline keyboard.
type Keyboard struct {
	Rows [][]Button `json:"inline_keyboard"`
}

// BotCommand is one entry of the command menu.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// APIError is a non-OK Telegram response.
type APIError struct {
	Code        int
	Description string
	RetryAfter  int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("telegram: %d: %s", e.Code, e.Description)
}

// Client talks to the Telegram Bot API over long polling only.
type Client struct {
	Token string
	Base  string
	HTTP  *http.Client
}

// NewClient builds a client for the real Bot API.
func NewClient(token string) *Client {
	return &Client{
		Token: token,
		Base:  "https://api.telegram.org",
		HTTP:  &http.Client{Timeout: 60 * time.Second},
	}
}

// GetMe checks the token without sending anything.
func (c *Client) GetMe(ctx context.Context) (User, error) {
	var u User
	err := c.call(ctx, "getMe", map[string]any{}, &u)
	return u, err
}

// GetUpdates long-polls for new updates.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeout time.Duration) ([]Update, error) {
	var out []Update
	payload := map[string]any{
		"offset":          offset,
		"timeout":         int(timeout.Seconds()),
		"allowed_updates": []string{"message", "callback_query"},
	}
	if err := c.call(ctx, "getUpdates", payload, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SendMessage sends a text message and returns its id.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, kb *Keyboard) (int, error) {
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	if kb != nil {
		payload["reply_markup"] = kb
	}
	var msg Message
	if err := c.call(ctx, "sendMessage", payload, &msg); err != nil {
		return 0, err
	}
	return msg.ID, nil
}

// EditMessage replaces the text of an existing message.
func (c *Client) EditMessage(ctx context.Context, chatID int64, msgID int, text string, kb *Keyboard) error {
	payload := map[string]any{
		"chat_id":                  chatID,
		"message_id":               msgID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	if kb != nil {
		payload["reply_markup"] = kb
	}
	return c.call(ctx, "editMessageText", payload, nil)
}

// SendPhoto sends one image by URL with a caption and optional keyboard.
func (c *Client) SendPhoto(ctx context.Context, chatID int64, photo, caption string, kb *Keyboard) (int, error) {
	payload := map[string]any{"chat_id": chatID, "photo": photo, "caption": caption}
	if kb != nil {
		payload["reply_markup"] = kb
	}
	var msg Message
	if err := c.call(ctx, "sendPhoto", payload, &msg); err != nil {
		return 0, err
	}
	return msg.ID, nil
}

// EditCaption replaces the caption and keyboard of a photo message.
func (c *Client) EditCaption(ctx context.Context, chatID int64, msgID int, caption string, kb *Keyboard) error {
	payload := map[string]any{"chat_id": chatID, "message_id": msgID, "caption": caption}
	if kb != nil {
		payload["reply_markup"] = kb
	}
	return c.call(ctx, "editMessageCaption", payload, nil)
}

// DeleteMessage removes a message the bot sent.
func (c *Client) DeleteMessage(ctx context.Context, chatID int64, msgID int) error {
	return c.call(ctx, "deleteMessage", map[string]any{"chat_id": chatID, "message_id": msgID}, nil)
}

// SendMediaGroup sends up to 10 photos as one album.
func (c *Client) SendMediaGroup(ctx context.Context, chatID int64, photos []string) error {
	if len(photos) == 0 {
		return nil
	}
	if len(photos) > 10 {
		photos = photos[:10]
	}
	media := make([]map[string]string, 0, len(photos))
	for _, p := range photos {
		media = append(media, map[string]string{"type": "photo", "media": p})
	}
	return c.call(ctx, "sendMediaGroup", map[string]any{"chat_id": chatID, "media": media}, nil)
}

// Send satisfies Notifier (no keyboard).
func (c *Client) Send(ctx context.Context, chatID int64, text string) (int, error) {
	return c.SendMessage(ctx, chatID, text, nil)
}

// Edit satisfies Notifier (no keyboard).
func (c *Client) Edit(ctx context.Context, chatID int64, msgID int, text string) error {
	return c.EditMessage(ctx, chatID, msgID, text, nil)
}

// AnswerCallback clears the button spinner.
func (c *Client) AnswerCallback(ctx context.Context, id, text string) error {
	payload := map[string]any{"callback_query_id": id}
	if text != "" {
		payload["text"] = text
	}
	return c.call(ctx, "answerCallbackQuery", payload, nil)
}

// SetMyCommands publishes the command menu.
func (c *Client) SetMyCommands(ctx context.Context, cmds []BotCommand) error {
	return c.call(ctx, "setMyCommands", map[string]any{"commands": cmds}, nil)
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (c *Client) call(ctx context.Context, method string, payload map[string]any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	url := strings.TrimRight(c.Base, "/") + "/bot" + c.Token + "/" + method
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			if attempt == 3 {
				return err
			}
			sleepCtx(ctx, backoff(attempt))
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()

		var api apiResponse
		if err := json.Unmarshal(raw, &api); err != nil {
			lastErr = fmt.Errorf("telegram: decode %s: %w", method, err)
			if resp.StatusCode < 500 {
				return lastErr
			}
			sleepCtx(ctx, backoff(attempt))
			continue
		}
		if api.OK {
			if out != nil && len(api.Result) > 0 {
				return json.Unmarshal(api.Result, out)
			}
			return nil
		}
		apiErr := &APIError{Code: api.ErrorCode, Description: api.Description, RetryAfter: api.Parameters.RetryAfter}
		if api.ErrorCode == http.StatusTooManyRequests || api.ErrorCode >= 500 {
			lastErr = apiErr
			if attempt == 3 {
				return apiErr
			}
			delay := time.Duration(api.Parameters.RetryAfter) * time.Second
			if delay <= 0 {
				delay = backoff(attempt)
			}
			sleepCtx(ctx, delay)
			continue
		}
		return apiErr
	}
	return lastErr
}

func backoff(attempt int) time.Duration {
	d := time.Second << uint(attempt)
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
