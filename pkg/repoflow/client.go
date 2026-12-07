package repoflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// APIErrors is returned by DoRequest, and so by every client method, when the
// API answers with an HTTP status >= 400.
type APIErrors struct {
	// StatusCode is the HTTP status code of the response.
	StatusCode int      `json:"-"`
	Errors     []string `json:"errors"`
}

func NewClient(baseUrl string, token string) *Client {
	return &Client{
		BaseURL: baseUrl,
		Token:   token,
		HTTPClient: &http.Client{
			Timeout: time.Minute,
		},
	}
}

func (e *APIErrors) Error() string {
	if len(e.Errors) == 0 {
		if e.StatusCode != 0 {
			return fmt.Sprintf("api error: status %d (%s)", e.StatusCode, http.StatusText(e.StatusCode))
		}
		return "unknown api error"
	}
	return fmt.Sprintf("api error: %v", strings.Join(e.Errors, "; "))
}

// IsNotFound reports whether err, or an error it wraps, is an API error with
// the HTTP status 404 Not Found.
func IsNotFound(err error) bool {
	var apiErrs *APIErrors
	return errors.As(err, &apiErrs) && apiErrs.StatusCode == http.StatusNotFound
}

func (c *Client) DoRequest(method, path string, body interface{}, result interface{}) error {
	var bodyReader io.Reader

	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewBuffer(jsonBody)
	}

	url := fmt.Sprintf("%s%s", c.BaseURL, path)
	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.Token))
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		errs := &APIErrors{StatusCode: resp.StatusCode}
		bodyBytes, _ := io.ReadAll(resp.Body)

		// Keep only the status when the body is not a JSON list of errors
		if len(bodyBytes) > 0 && json.Unmarshal(bodyBytes, errs) != nil {
			errs.Errors = nil
		}
		errs.StatusCode = resp.StatusCode

		return errs
	}

	if result != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}

	return nil
}
