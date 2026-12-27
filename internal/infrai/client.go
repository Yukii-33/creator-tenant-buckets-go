package infrai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.infrai.cc"

type APIError struct {
	Status int
	Code   string
	Detail json.RawMessage
}

func (e *APIError) Error() string {
	return fmt.Sprintf("infrai request rejected: status=%d code=%s", e.Status, e.Code)
}

type Client struct {
	baseURL    string
	key        string
	http       *http.Client
	maxRetries int
}

func New(baseURL, key string, httpClient *http.Client) (*Client, error) {
	if key == "" {
		return nil, errors.New("INFRAI_API_KEY is required")
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), key: key, http: httpClient, maxRetries: 3}, nil
}

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    json.RawMessage `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type errorBody struct {
	Code string `json:"code"`
}

func (c *Client) call(ctx context.Context, method, path string, body any, out any) error {
	var encoded []byte
	var err error
	if body != nil {
		encoded, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(encoded))
		if err != nil {
			return fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		res, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("send request: %w", err)
		}
		payload, readErr := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read response: %w", readErr)
		}

		var env envelope
		if err := json.Unmarshal(payload, &env); err != nil {
			return fmt.Errorf("decode response envelope: %w", err)
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < c.maxRetries {
			if err := sleepContext(ctx, retryDelay(res.Header.Get("Retry-After"), attempt)); err != nil {
				return err
			}
			continue
		}
		if !env.OK {
			var apiErr errorBody
			_ = json.Unmarshal(env.Error, &apiErr)
			return &APIError{Status: res.StatusCode, Code: apiErr.Code, Detail: env.Error}
		}
		if res.StatusCode >= 500 {
			return fmt.Errorf("infrai transport status %d", res.StatusCode)
		}
		if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
			if err := json.Unmarshal(env.Data, out); err != nil {
				return fmt.Errorf("decode response data: %w", err)
			}
		}
		return nil
	}
}

func retryDelay(header string, attempt int) time.Duration {
	if seconds, err := strconv.Atoi(header); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	return time.Duration(1<<attempt) * 100 * time.Millisecond
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func segment(value string) string { return url.PathEscape(value) }

// StorageBucketCreate maps to infrai.storage.bucket.create.
func (c *Client) StorageBucketCreate(ctx context.Context, name string) error {
	return c.call(ctx, http.MethodPost, "/v1/storage/bucket/create", map[string]any{
		"name": name,
	}, nil)
}

func (c *Client) StorageBucketDelete(ctx context.Context, bucket string) error {
	return c.call(ctx, http.MethodDelete, "/v1/storage/bucket/delete/"+segment(bucket), nil, nil)
}

type CreatedKey struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

func (c *Client) AccountKeyCreate(ctx context.Context, name, idempotencyKey string) (CreatedKey, error) {
	var created CreatedKey
	err := c.call(ctx, http.MethodPost, "/v1/account/keys/create", map[string]any{
		"name":            name,
		"idempotency_key": idempotencyKey,
	}, &created)
	return created, err
}

func (c *Client) AccountKeyRevoke(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodDelete, "/v1/account/keys/revoke/"+segment(id), nil, nil)
}
