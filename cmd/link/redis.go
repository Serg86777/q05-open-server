package main

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type redisClient struct {
	conn net.Conn
	r    *bufio.Reader
}

func dialRedis(addr, password string) (*redisClient, error) {
	return dialRedisDB(addr, password, "4")
}

func dialRedisDB(addr, password, db string) (*redisClient, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	c := &redisClient{conn: conn, r: bufio.NewReader(conn)}
	if err := c.cmd("AUTH", password); err != nil {
		conn.Close()
		return nil, err
	}
	if err := c.cmd("SELECT", db); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *redisClient) Close() error { return c.conn.Close() }

func (c *redisClient) cmd(args ...string) error {
	if _, err := c.call(args...); err != nil {
		return err
	}
	return nil
}

func (c *redisClient) call(args ...string) (string, error) {
	if err := c.write(args...); err != nil {
		return "", err
	}
	value, _, err := c.readValue()
	return value, err
}

func (c *redisClient) get(key string) (string, bool, error) {
	if err := c.write("GET", key); err != nil {
		return "", false, err
	}
	return c.readValue()
}

func (c *redisClient) write(args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	_, err := c.conn.Write([]byte(b.String()))
	return err
}

func (c *redisClient) readValue() (string, bool, error) {
	prefix, err := c.r.ReadByte()
	if err != nil {
		return "", false, err
	}
	line, err := c.r.ReadString('\n')
	if err != nil {
		return "", false, err
	}
	line = strings.TrimRight(line, "\r\n")
	switch prefix {
	case '+', ':':
		return line, true, nil
	case '-':
		return "", false, fmt.Errorf("redis: %s", line)
	case '$':
		n, err := strconv.Atoi(line)
		if err != nil {
			return "", false, err
		}
		if n < 0 {
			return "", false, nil
		}
		buf := make([]byte, n+2)
		if _, err := ioReadFull(c.r, buf); err != nil {
			return "", false, err
		}
		return string(buf[:n]), true, nil
	default:
		return "", false, fmt.Errorf("redis type %q", prefix)
	}
}

func ioReadFull(r *bufio.Reader, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		got, err := r.Read(buf[n:])
		n += got
		if err != nil {
			return n, err
		}
	}
	return n, nil
}
