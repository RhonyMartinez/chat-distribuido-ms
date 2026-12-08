package services

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	PresenceTTL = 30 * time.Second
	TypingTTL   = 3 * time.Second
)

// RedisBroker implementa Pub/Sub y claves con TTL mediante el protocolo RESP.
// No requiere redis/go-redis y puede enlazarse directamente con el Redis externo.
type RedisBroker struct {
	address  string
	password string
	db       int
	mu       sync.Mutex
	subs     map[string]*redisSubscription
	closed   bool
}

type redisSubscription struct {
	conn net.Conn
	done chan struct{}
}

func RedisURL(raw string) (address, password string, db int) {
	if raw == "" {
		raw = "redis://redis:6379"
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw, "", 0
	}
	address = parsed.Host
	if address == "" {
		address = "redis:6379"
	}
	if parsed.User != nil {
		password, _ = parsed.User.Password()
	}
	if parsed.Path != "" && parsed.Path != "/" {
		d, err := strconv.Atoi(strings.TrimPrefix(parsed.Path, "/"))
		if err == nil {
			db = d
		}
	}
	return
}

func NewRedisBroker(rawURL string) *RedisBroker {
	address, password, db := RedisURL(rawURL)
	return &RedisBroker{address: address, password: password, db: db, subs: make(map[string]*redisSubscription)}
}

func (r *RedisBroker) Dial() (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", r.address, 3*time.Second)
	if err != nil {
		return nil, err
	}
	if r.password != "" {
		if _, err := r.commandConn(conn, "AUTH", r.password); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	if r.db != 0 {
		if _, err := r.commandConn(conn, "SELECT", strconv.Itoa(r.db)); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func (r *RedisBroker) Ping() error {
	conn, err := r.Dial()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = r.commandConn(conn, "PING")
	return err
}

func encodeCommand(args ...string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	return []byte(b.String())
}

func readRESP(rd *bufio.Reader) (interface{}, error) {
	prefix, err := rd.ReadByte()
	if err != nil {
		return nil, err
	}
	switch prefix {
	case '+':
		line, err := rd.ReadString('\n')
		if err != nil {
			return nil, err
		}
		return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), nil
	case '-':
		line, err := rd.ReadString('\n')
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("redis: %s", strings.TrimSpace(line))
	case ':':
		line, err := rd.ReadString('\n')
		if err != nil {
			return nil, err
		}
		n, parseErr := strconv.Atoi(strings.TrimSpace(line))
		return n, parseErr
	case '$':
		line, err := rd.ReadString('\n')
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			return nil, err
		}
		if n == -1 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(rd, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		line, err := rd.ReadString('\n')
		if err != nil {
			return nil, err
		}
		n, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			return nil, err
		}
		items := make([]interface{}, n)
		for i := 0; i < n; i++ {
			items[i], err = readRESP(rd)
			if err != nil {
				return nil, err
			}
		}
		return items, nil
	default:
		return nil, fmt.Errorf("redis: respuesta no válida: %q", prefix)
	}
}

func (r *RedisBroker) commandConn(conn net.Conn, args ...string) (interface{}, error) {
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return nil, err
	}
	if _, err := conn.Write(encodeCommand(args...)); err != nil {
		return nil, err
	}
	value, err := readRESP(bufio.NewReader(conn))
	_ = conn.SetDeadline(time.Time{})
	return value, err
}

func (r *RedisBroker) Publish(sala string, payload []byte) error {
	conn, err := r.Dial()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = r.commandConn(conn, "PUBLISH", "chat:sala:"+sala, string(payload))
	return err
}

func (r *RedisBroker) Subscribe(sala string, callback func([]byte)) error {
	channel := "chat:sala:" + sala
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return fmt.Errorf("redis broker cerrado")
	}
	if r.subs[channel] != nil {
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()

	conn, err := r.Dial()
	if err != nil {
		return err
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return err
	}
	if _, err := conn.Write(encodeCommand("SUBSCRIBE", channel)); err != nil {
		_ = conn.Close()
		return err
	}

	sub := &redisSubscription{conn: conn, done: make(chan struct{})}
	r.mu.Lock()
	r.subs[channel] = sub
	r.mu.Unlock()

	go func() {
		rd := bufio.NewReader(conn)
		for {
			item, err := readRESP(rd)
			if err != nil {
				return
			}
			values, ok := item.([]interface{})
			if !ok || len(values) != 3 {
				continue
			}
			typo, _ := values[0].(string)
			payload, _ := values[2].(string)
			if typo == "message" {
				callback([]byte(payload))
			}
		}
	}()
	return nil
}

func (r *RedisBroker) Unsubscribe(sala string) {
	channel := "chat:sala:" + sala
	r.mu.Lock()
	sub := r.subs[channel]
	delete(r.subs, channel)
	r.mu.Unlock()
	if sub != nil {
		close(sub.done)
		_ = sub.conn.Close()
	}
}

func (r *RedisBroker) RenovarPresencia(usuario, instancia string) error {
	conn, err := r.Dial()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = r.commandConn(conn, "SET", "presence:"+usuario, instancia, "EX", "30")
	return err
}

func (r *RedisBroker) MarcarEscribiendo(sala, usuario string) error {
	conn, err := r.Dial()
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = r.commandConn(conn, "SET", "typing:"+sala+":"+usuario, "1", "EX", "3")
	return err
}

func (r *RedisBroker) EstaEscribiendo(sala, usuario string) (bool, error) {
	conn, err := r.Dial()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	value, err := r.commandConn(conn, "EXISTS", "typing:"+sala+":"+usuario)
	if err != nil {
		return false, err
	}
	n, _ := value.(int)
	return n == 1, nil
}

func (r *RedisBroker) Presencias() ([]string, error) {
	conn, err := r.Dial()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	var usuarios []string
	cursor := "0"
	for {
		value, err := r.commandConn(conn, "SCAN", cursor, "MATCH", "presence:*", "COUNT", "100")
		if err != nil {
			return nil, err
		}
		items, ok := value.([]interface{})
		if !ok || len(items) != 2 {
			return nil, fmt.Errorf("respuesta SCAN inesperada")
		}
		cursor, _ = items[0].(string)
		keys, _ := items[1].([]interface{})
		for _, item := range keys {
			key, _ := item.(string)
			usuarios = append(usuarios, strings.TrimPrefix(key, "presence:"))
		}
		if cursor == "0" {
			break
		}
	}
	return usuarios, nil
}

func (r *RedisBroker) Close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	subs := make([]*redisSubscription, 0, len(r.subs))
	for _, sub := range r.subs {
		subs = append(subs, sub)
	}
	r.subs = make(map[string]*redisSubscription)
	r.mu.Unlock()
	for _, sub := range subs {
		close(sub.done)
		_ = sub.conn.Close()
	}
}
