package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	maxAttempts       = 3
	initialBackoff    = 2 * time.Second
	maxResponseBytes  = 10 << 20
	errorPreviewBytes = 500
)

type statusError struct {
	status int
	body   string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("provider returned HTTP %d: %s", e.status, e.body)
}

type transportError struct {
	err error
}

func (e *transportError) Error() string { return "provider request failed: " + e.err.Error() }
func (e *transportError) Unwrap() error { return e.err }

// postJSON sends payload and decodes the response into out, retrying rate limits,
// server errors and network failures with exponential backoff.
func postJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode provider request: %w", err)
	}
	backoff := initialBackoff
	for attempt := 1; ; attempt++ {
		err = postOnce(ctx, client, url, headers, body, out)
		if err == nil || attempt == maxAttempts || !retryable(ctx, err) {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(backoff):
		}
		backoff *= 2
	}
}

func postOnce(ctx context.Context, client *http.Client, url string, headers map[string]string, body []byte, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build provider request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return &transportError{err: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return &transportError{err: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &statusError{status: response.StatusCode, body: preview(data)}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode provider response: %w (body: %s)", err, preview(data))
	}
	return nil
}

func retryable(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var status *statusError
	if errors.As(err, &status) {
		return status.status == http.StatusTooManyRequests || status.status >= http.StatusInternalServerError
	}
	var transport *transportError
	return errors.As(err, &transport)
}

func preview(data []byte) string {
	if len(data) <= errorPreviewBytes {
		return string(data)
	}
	return string(data[:errorPreviewBytes]) + "…"
}
