package services

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/rabbitmq/amqp091-go"
)

const defaultRabbitMQURL = "amqp://unichat:unichat@rabbitmq:5672/"

type RabbitMQConsumer struct {
	processor *WebhookProcessor
	url       string
}

func NewRabbitMQConsumer(processor *WebhookProcessor, rabbitURL string) *RabbitMQConsumer {
	if rabbitURL == "" {
		rabbitURL = os.Getenv("RABBITMQ_URL")
	}
	if rabbitURL == "" {
		rabbitURL = defaultRabbitMQURL
	}
	return &RabbitMQConsumer{processor: processor, url: rabbitURL}
}

func (c *RabbitMQConsumer) Run() {
	backoff := time.Second
	for {
		connected, err := c.consumeConnection()
		if connected {
			backoff = time.Second
		}
		if err != nil {
			log.Printf("RabbitMQ consumer connection failed: %s; retrying in %s", strings.ReplaceAll(err.Error(), c.url, "[url]"), backoff)
		} else {
			log.Printf("RabbitMQ consumer disconnected; retrying in %s", backoff)
		}
		time.Sleep(backoff)
		if backoff < 10*time.Second {
			backoff *= 2
			if backoff > 10*time.Second {
				backoff = 10 * time.Second
			}
		}
	}
}

func (c *RabbitMQConsumer) consumeConnection() (bool, error) {
	connection, err := amqp091.Dial(c.url)
	if err != nil {
		return false, err
	}
	defer connection.Close()

	channel, err := connection.Channel()
	if err != nil {
		return false, err
	}
	defer channel.Close()

	if err := channel.ExchangeDeclare("chat.events", "fanout", true, false, false, false, nil); err != nil {
		return false, err
	}
	if err := channel.ExchangeDeclare("chat.events.dlx", "fanout", true, false, false, false, nil); err != nil {
		return false, err
	}
	dlq, err := channel.QueueDeclare("q.notificaciones.dlq", true, false, false, false, nil)
	if err != nil {
		return false, err
	}
	if err := channel.QueueBind(dlq.Name, "", "chat.events.dlx", false, nil); err != nil {
		return false, err
	}
	queue, err := channel.QueueDeclare("q.notificaciones", true, false, false, false, amqp091.Table{
		"x-dead-letter-exchange": "chat.events.dlx",
	})
	if err != nil {
		return false, err
	}
	if err := channel.QueueBind(queue.Name, "", "chat.events", false, nil); err != nil {
		return false, err
	}
	if err := channel.Qos(1, 0, false); err != nil {
		return false, err
	}
	deliveries, err := channel.Consume(queue.Name, "", false, false, false, false, nil)
	if err != nil {
		return false, err
	}

	for delivery := range deliveries {
		_, outcome := c.processor.ProcesarEvento(delivery.Body)
		switch outcome {
		case OutcomeSuccess:
			if err := delivery.Ack(false); err != nil {
				return true, fmt.Errorf("ack delivery: %w", err)
			}
		default:
			if err := delivery.Reject(false); err != nil {
				return true, fmt.Errorf("reject delivery: %w", err)
			}
		}
	}
	return true, fmt.Errorf("RabbitMQ delivery channel closed")
}
