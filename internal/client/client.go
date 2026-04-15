package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Client struct {
	Token   string
	BaseURL string
	HTTP    *http.Client
}

func New(token, baseURL string) *Client {
	if baseURL == "" {
		baseURL = "https://api.telegram.org"
	}
	return &Client{
		Token:   token,
		BaseURL: baseURL,
		HTTP:    &http.Client{Timeout: 120 * time.Second},
	}
}

// IsFileUpload reports whether the value is a local file reference (prefixed with "@").
func IsFileUpload(v any) bool {
	s, ok := v.(string)
	return ok && strings.HasPrefix(s, "@")
}

// Call invokes a Bot API method. Params with "@path" values trigger multipart/form-data
// file uploads; otherwise the request is application/json. Returns the raw response body.
func (c *Client) Call(method string, params map[string]any) ([]byte, int, error) {
	url := fmt.Sprintf("%s/bot%s/%s", c.BaseURL, c.Token, method)

	hasUpload := false
	for _, v := range params {
		if IsFileUpload(v) {
			hasUpload = true
			break
		}
	}

	var req *http.Request
	var err error
	if hasUpload {
		body, contentType, berr := buildMultipart(params)
		if berr != nil {
			return nil, 0, berr
		}
		req, err = http.NewRequest(http.MethodPost, url, body)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Content-Type", contentType)
	} else {
		buf, merr := json.Marshal(params)
		if merr != nil {
			return nil, 0, fmt.Errorf("encode params: %w", merr)
		}
		req, err = http.NewRequest(http.MethodPost, url, bytes.NewReader(buf))
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read body: %w", err)
	}
	return body, resp.StatusCode, nil
}

func buildMultipart(params map[string]any) (*bytes.Buffer, string, error) {
	buf := &bytes.Buffer{}
	w := multipart.NewWriter(buf)
	for k, v := range params {
		if IsFileUpload(v) {
			path := v.(string)[1:]
			if err := attachFile(w, k, path); err != nil {
				return nil, "", fmt.Errorf("attach %s: %w", k, err)
			}
			continue
		}
		var str string
		switch vv := v.(type) {
		case string:
			str = vv
		default:
			b, err := json.Marshal(vv)
			if err != nil {
				return nil, "", fmt.Errorf("encode field %s: %w", k, err)
			}
			str = string(b)
		}
		if err := w.WriteField(k, str); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf, w.FormDataContentType(), nil
}

func attachFile(w *multipart.Writer, field, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	part, err := w.CreateFormFile(field, filepath.Base(path))
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f)
	return err
}
