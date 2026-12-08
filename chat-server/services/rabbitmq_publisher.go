package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"unichat/chat-server/entities"
)

const defaultRabbitMQURL = "amqp://unichat:unichat@localhost:5672/"

type RabbitMQPublisher struct {
	url string
	mu  sync.Mutex

	connection *amqp091.Connection
	channel    *amqp091.Channel
	confirms   <-chan amqp091.Confirmation
}

func NewRabbitMQPublisher(ctx context.Context, address string) (*RabbitMQPublisher, error) {
	if address == "" {
		address = defaultRabbitMQURL
	}
	publisher := &RabbitMQPublisher{url: address}
	if err := publisher.connect(ctx); err != nil {
		return nil, fmt.Errorf("connect chat event publisher to RabbitMQ: %w", err)
	}
	return publisher, nil
}

func (p *RabbitMQPublisher) Publish(ctx context.Context, event entities.MessageEvent) error {
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode chat event: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if err := p.ensureConnected(ctx); err != nil {
			lastErr = err
		} else if err := p.channel.PublishWithContext(ctx, "chat.events", "", false, false, amqp091.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp091.Persistent,
			MessageId:    event.EventID,
			Timestamp:    time.Now().UTC(),
			Body:         body,
		}); err != nil {
			lastErr = fmt.Errorf("publish to chat.events: %w", err)
			p.closeLocked()
		} else {
			select {
			case confirmation, ok := <-p.confirms:
				if ok && confirmation.Ack {
					return nil
				}
				lastErr = errors.New("RabbitMQ did not confirm the chat event")
				p.closeLocked()
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
				lastErr = errors.New("timed out waiting for RabbitMQ publisher confirmation")
				p.closeLocked()
			}
		}
		if attempt < 3 {
			timer := time.NewTimer(time.Duration(attempt) * 200 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return fmt.Errorf("publish chat event %s after 3 attempts: %w", event.EventID, lastErr)
}

func (p *RabbitMQPublisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.channel == nil && p.connection == nil {
		return nil
	}
	p.closeLocked()
	return nil
}

func (p *RabbitMQPublisher) ensureConnected(ctx context.Context) error {
	if p.connection != nil && !p.connection.IsClosed() && p.channel != nil && !p.channel.IsClosed() {
		return nil
	}
	p.closeLocked()
	return p.connect(ctx)
}

func (p *RabbitMQPublisher) connect(ctx context.Context) error {
	connection, err := amqp091.DialConfig(p.url, amqp091.Config{
		Dial: func(network, address string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, address)
		},
	})
	if err != nil {
		return err
	}
	channel, err := connection.Channel()
	if err != nil {
		connection.Close()
		return err
	}
	if err := declareChatTopology(channel); err != nil {
		channel.Close()
		connection.Close()
		return err
	}
	if err := channel.Confirm(false); err != nil {
		channel.Close()
		connection.Close()
		return err
	}
	p.connection = connection
	p.channel = channel
	p.confirms = channel.NotifyPublish(make(chan amqp091.Confirmation, 1))
	return nil
}

func declareChatTopology(channel *amqp091.Channel) error {
	if err := channel.ExchangeDeclare("chat.events", "fanout", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare chat.events exchange: %w", err)
	}
	if err := channel.ExchangeDeclare("chat.events.dlx", "fanout", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare chat.events.dlx exchange: %w", err)
	}
	history, err := channel.QueueDeclare("q.historial", true, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("declare q.historial: %w", err)
	}
	if err := channel.QueueBind(history.Name, "", "chat.events", false, nil); err != nil {
		return fmt.Errorf("bind q.historial: %w", err)
	}
	deadLetter, err := channel.QueueDeclare("q.notificaciones.dlq", true, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("declare q.notificaciones.dlq: %w", err)
	}
	if err := channel.QueueBind(deadLetter.Name, "", "chat.events.dlx", false, nil); err != nil {
		return fmt.Errorf("bind q.notificaciones.dlq: %w", err)
	}
	notifications, err := channel.QueueDeclare("q.notificaciones", true, false, false, false, amqp091.Table{
		"x-dead-letter-exchange": "chat.events.dlx",
	})
	if err != nil {
		return fmt.Errorf("declare q.notificaciones: %w", err)
	}
	if err := channel.QueueBind(notifications.Name, "", "chat.events", false, nil); err != nil {
		return fmt.Errorf("bind q.notificaciones: %w", err)
	}
	return nil
}

func (p *RabbitMQPublisher) closeLocked() {
	if p.channel != nil {
		_ = p.channel.Close()
		p.channel = nil
	}
	if p.connection != nil {
		_ = p.connection.Close()
		p.connection = nil
	}
	p.confirms = nil
}
