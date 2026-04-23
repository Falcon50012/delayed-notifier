package queue

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/wb-go/wbf/rabbitmq"
	"github.com/wb-go/wbf/retry"
)

const (
	ExchangeName = "notifications"
	QueueName    = "notifications"
	RoutingKey   = "notifications"
)

type DeliveryMessage struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

func EncodeDeliveryMessage(id, token string) ([]byte, error) {
	return json.Marshal(DeliveryMessage{ID: id, Token: token})
}

func DecodeDeliveryMessage(body []byte) (DeliveryMessage, error) {
	var msg DeliveryMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return DeliveryMessage{}, err
	}
	return msg, nil
}

func NewClient(url string) (*rabbitmq.RabbitClient, error) {
	retryStrat := retry.Strategy{Attempts: 5, Delay: 2 * time.Second, Backoff: 2}

	cfg := rabbitmq.ClientConfig{
		URL:            url,
		ConnectionName: "delayednotifier",
		ConnectTimeout: 10 * time.Second,
		Heartbeat:      10 * time.Second,
		ProducingStrat: retryStrat,
		ConsumingStrat: retryStrat,
		ReconnectStrat: retry.Strategy{Attempts: 0, Delay: 2 * time.Second, Backoff: 2},
	}

	client, err := rabbitmq.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("rabbitmq connect: %w", err)
	}

	if err := client.DeclareExchange(ExchangeName, "direct", true, false, false, nil); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("declare exchange: %w", err)
	}

	if err := client.DeclareQueue(
		QueueName, ExchangeName, RoutingKey,
		true,
		false,
		true,
		nil,
	); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("declare queue: %w", err)
	}

	return client, nil
}
