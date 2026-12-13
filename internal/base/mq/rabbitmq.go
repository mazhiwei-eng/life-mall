package mq

import (
	"context"
	"errors"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/spf13/viper"
	"life-mall/internal/base/constants"
	"life-mall/pkg/log"
	"go.uber.org/zap"
	"sync"
	"time"
)

type HandlerFunc func(ctx context.Context, body []byte) error

// RabbitMQ manages a resilient AMQP connection with Publisher Confirm and auto-reconnecting consumers.
type RabbitMQ struct {
	url       string
	logger    *log.Logger
	mu        sync.Mutex
	conn      *amqp.Connection
	pubCh     *amqp.Channel
	confirmCh <-chan amqp.Confirmation

	subMu    sync.Mutex
	handlers map[string]HandlerFunc
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func NewRabbitMQ(conf *viper.Viper, logger *log.Logger) *RabbitMQ {
	url := conf.GetString("data.rabbitmq.url")
	if url == "" {
		url = "amqp://guest:guest@127.0.0.1:5673/"
	}
	return &RabbitMQ{
		url:      url,
		logger:   logger,
		handlers: make(map[string]HandlerFunc),
	}
}

func (m *RabbitMQ) ensureTopology(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(
		constants.SeckillExchangeName,
		"direct",
		true,
		false,
		false,
		false,
		nil,
	); err != nil {
		return err
	}
	q, err := ch.QueueDeclare(
		constants.SeckillQueueName,
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return err
	}
	return ch.QueueBind(
		q.Name,
		constants.SeckillRoutingKey,
		constants.SeckillExchangeName,
		false,
		nil,
	)
}

func (m *RabbitMQ) ensurePubChannelLocked() (*amqp.Channel, <-chan amqp.Confirmation, error) {
	if m.conn != nil && !m.conn.IsClosed() && m.pubCh != nil && !m.pubCh.IsClosed() {
		return m.pubCh, m.confirmCh, nil
	}

	if m.pubCh != nil {
		_ = m.pubCh.Close()
		m.pubCh = nil
		m.confirmCh = nil
	}
	if m.conn == nil || m.conn.IsClosed() {
		conn, err := amqp.DialConfig(m.url, amqp.Config{
			Heartbeat: 10 * time.Second,
			Dial:      amqp.DefaultDial(3 * time.Second),
		})
		if err != nil {
			return nil, nil, err
		}
		m.conn = conn
	}

	ch, err := m.conn.Channel()
	if err != nil {
		_ = m.conn.Close()
		m.conn = nil
		return nil, nil, err
	}
	if err := m.ensureTopology(ch); err != nil {
		_ = ch.Close()
		return nil, nil, err
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return nil, nil, err
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 64))
	m.pubCh = ch
	m.confirmCh = confirms
	return m.pubCh, m.confirmCh, nil
}

func (m *RabbitMQ) resetPubChannelLocked() {
	if m.pubCh != nil {
		_ = m.pubCh.Close()
		m.pubCh = nil
	}
	m.confirmCh = nil
}

func (m *RabbitMQ) PublishWithConfirm(ctx context.Context, exchange, routingKey, messageID string, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	ch, confirms, err := m.ensurePubChannelLocked()
	if err != nil {
		return err
	}

	pubErr := ch.PublishWithContext(ctx, exchange, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    messageID,
		Timestamp:    time.Now(),
		Body:         body,
	})
	if pubErr != nil {
		m.resetPubChannelLocked()
		return pubErr
	}

	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()

	select {
	case confirm, ok := <-confirms:
		if !ok {
			m.resetPubChannelLocked()
			return errors.New("rabbitmq publisher confirm channel closed")
		}
		if !confirm.Ack {
			return errors.New("rabbitmq publisher confirm nack")
		}
		return nil
	case <-timer.C:
		// Reset channel so any late confirmation cannot desynchronize subsequent publishes.
		m.resetPubChannelLocked()
		return errors.New("rabbitmq publisher confirm timeout")
	case <-ctx.Done():
		m.resetPubChannelLocked()
		return ctx.Err()
	}
}

func (m *RabbitMQ) Subscribe(queue string, handler HandlerFunc) {
	m.subMu.Lock()
	defer m.subMu.Unlock()
	m.handlers[queue] = handler
}

func (m *RabbitMQ) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	m.subMu.Lock()
	m.cancel = cancel
	handlers := make(map[string]HandlerFunc, len(m.handlers))
	for k, v := range m.handlers {
		handlers[k] = v
	}
	m.subMu.Unlock()

	for queue, fn := range handlers {
		m.wg.Add(1)
		go m.consumeLoop(runCtx, queue, fn)
	}
	<-runCtx.Done()
	return nil
}

func (m *RabbitMQ) Stop(_ context.Context) error {
	m.subMu.Lock()
	cancel := m.cancel
	m.subMu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wg.Wait()

	m.mu.Lock()
	if m.pubCh != nil {
		_ = m.pubCh.Close()
		m.pubCh = nil
	}
	if m.conn != nil {
		_ = m.conn.Close()
		m.conn = nil
	}
	m.mu.Unlock()
	return nil
}

func (m *RabbitMQ) consumeLoop(ctx context.Context, queue string, handler HandlerFunc) {
	defer m.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		conn, err := amqp.DialConfig(m.url, amqp.Config{
			Heartbeat: 10 * time.Second,
			Dial:      amqp.DefaultDial(3 * time.Second),
		})
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}

		ch, err := conn.Channel()
		if err != nil {
			_ = conn.Close()
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}
		if err := m.ensureTopology(ch); err != nil {
			_ = ch.Close()
			_ = conn.Close()
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}
		_ = ch.Qos(10, 0, false)

		deliveries, err := ch.Consume(queue, "", false, false, false, false, nil)
		if err != nil {
			_ = ch.Close()
			_ = conn.Close()
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}
		m.logger.Info("rabbitmq consumer connected", zap.String("queue", queue))

		closed := false
		for !closed {
			select {
			case <-ctx.Done():
				_ = ch.Close()
				_ = conn.Close()
				return
			case d, ok := <-deliveries:
				if !ok {
					closed = true
					break
				}
				if err := handler(ctx, d.Body); err != nil {
					m.logger.Warn("rabbitmq message handler failed, requeuing", zap.String("queue", queue), zap.Error(err))
					_ = d.Nack(false, true)
					time.Sleep(100 * time.Millisecond)
				} else {
					_ = d.Ack(false)
				}
			}
		}
		_ = ch.Close()
		_ = conn.Close()
	}
}
