package services

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/rabbitmq/amqp091-go"
)

const defaultRabbitMQURL = "amqp://unichat:unichat@rabbitmq:5672/"

type RabbitMQConsumer struct {
	service *HistoryService
	url     string
}

func NewRabbitMQConsumer(service *HistoryService, url string) *RabbitMQConsumer {
	if url == "" {
		url = os.Getenv("RABBITMQ_URL")
	}
	if url == "" {
		url = defaultRabbitMQURL
	}
	return &RabbitMQConsumer{service: service, url: url}
}

func (c *RabbitMQConsumer) Run() {
	backoff := time.Second
	for {
		connected := c.consumeConnection()
		if connected {
			backoff = time.Second
		}
		log.Printf("RabbitMQ consumer disconnected or unavailable; retrying in %s", backoff)
		time.Sleep(backoff)
		if backoff < 10*time.Second {
			backoff *= 2
			if backoff > 10*time.Second {
				backoff = 10 * time.Second
			}
		}
	}
}

func (c *RabbitMQConsumer) consumeConnection() bool {
	connection, err := amqp091.Dial(c.url)
	if err != nil {
		// Dial errors may include the URL, so never log their raw contents.
		return false
	}
	defer connection.Close()

	channel, err := connection.Channel()
	if err != nil {
		return false
	}
	defer channel.Close()

	if err := channel.ExchangeDeclare("chat.events", "fanout", true, false, false, false, nil); err != nil {
		return false
	}
	queue, err := channel.QueueDeclare("q.historial", true, false, false, false, nil)
	if err != nil {
		return false
	}
	if err := channel.QueueBind(queue.Name, "", "chat.events", false, nil); err != nil {
		return false
	}
	if err := channel.Qos(10, 0, false); err != nil {
		return false
	}
	deliveries, err := channel.Consume(queue.Name, "", false, false, false, false, nil)
	if err != nil {
		return false
	}

	for delivery := range deliveries {
		persistContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := c.service.ProcesarMensaje(persistContext, delivery.Body)
		cancel()
		if err != nil {
			if errors.Is(err, ErrInvalidEvent) {
				log.Printf("discarding invalid chat event: %v", err)
				if rejectErr := delivery.Reject(false); rejectErr != nil {
					return true
				}
				continue
			}
			log.Printf("could not persist history event; requeueing")
			if nackErr := delivery.Nack(false, true); nackErr != nil {
				log.Printf("could not requeue history event: %v", nackErr)
				return false
			}
			return false
		}
		if err := delivery.Ack(false); err != nil {
			return false
		}
	}
	return true
}
