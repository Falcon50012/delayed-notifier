package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wb-go/wbf/zlog"

	"github.com/Falcon50012/delayed-notifier/internal/model"
)

type TelegramNotifier struct {
	token      string
	httpClient *http.Client
}

func NewTelegramNotifier(token string) *TelegramNotifier {
	return &TelegramNotifier{
		token:      token,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

type tgResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
}

func (t *TelegramNotifier) Send(ctx context.Context, n *model.Notification) error {
	text := n.Message
	if n.Subject != "" {
		text = "*" + n.Subject + "*\n\n" + n.Message
	}

	apiURL := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", t.token)

	form := url.Values{}
	form.Set("chat_id", n.Recipient)
	form.Set("text", text)
	form.Set("parse_mode", "Markdown")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := t.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("telegram http: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var tgResp tgResponse
	if err := json.Unmarshal(body, &tgResp); err != nil {
		return fmt.Errorf("telegram decode: %w", err)
	}
	if !tgResp.OK {
		return fmt.Errorf("telegram api error: %s", tgResp.Description)
	}

	zlog.Logger.Info().
		Str("channel", "telegram").
		Str("id", n.ID).
		Str("chat_id", n.Recipient).
		Msg("[NOTIFY] telegram message sent")
	return nil
}
