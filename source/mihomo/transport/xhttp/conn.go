package xhttp

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/httputils"
)

type Conn struct {
	writer  io.WriteCloser
	reader  io.ReadCloser
	onClose func()
	httputils.NetAddr

	// deadlines
	mu        sync.Mutex
	deadline  *time.Timer
	closed    bool
	closeOnce sync.Once
	closeErr  error
}

func (c *Conn) Write(b []byte) (int, error) {
	return c.writer.Write(b)
}

func (c *Conn) Read(b []byte) (int, error) {
	return c.reader.Read(b)
}

func (c *Conn) Close() error {
	c.mu.Lock()
	c.closed = true
	if c.deadline != nil {
		c.deadline.Stop()
		c.deadline = nil
	}
	c.mu.Unlock()
	return c.closeResources()
}

func (c *Conn) closeResources() error {
	c.closeOnce.Do(func() {
		var writeErr, readErr error
		if c.writer != nil {
			writeErr = c.writer.Close()
		}
		if c.reader != nil {
			readErr = c.reader.Close()
		}
		if c.onClose != nil {
			c.onClose()
		}
		c.closeErr = errors.Join(writeErr, readErr)
	})
	return c.closeErr
}

func (c *Conn) SetReadDeadline(t time.Time) error  { return c.SetDeadline(t) }
func (c *Conn) SetWriteDeadline(t time.Time) error { return c.SetDeadline(t) }

func (c *Conn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	if c.deadline != nil {
		c.deadline.Stop()
		c.deadline = nil
	}
	if t.IsZero() {
		return nil
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Until(t), func() {
		c.mu.Lock()
		if c.closed || c.deadline != timer {
			c.mu.Unlock()
			return
		}
		c.closed = true
		c.deadline = nil
		c.mu.Unlock()
		_ = c.closeResources()
	})
	c.deadline = timer
	return nil
}
