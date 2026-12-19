package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"time"
)

// codexAppServer is a private, loopback-free stdio connection to Codex. The
// child has a dedicated home and workspace. Native Windows uses the host
// account, while the root Unix deployment drops to a separate UID.
type codexAppServer struct {
	home      string
	workspace string
	startMu   sync.Mutex
	writeMu   sync.Mutex
	mu        sync.Mutex
	cmd       *exec.Cmd
	in        io.WriteCloser
	seq       atomic.Uint64
	waiters   map[uint64]chan codexMessage
	events    chan codexMessage
	started   bool
	startErr  error
	turnMu    sync.Mutex
}

type codexMessage struct {
	ID     *uint64         `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
	Params json.RawMessage `json:"params"`
}

func newCodexAppServer(dataDir string) *codexAppServer {
	root := os.Getenv("CODEX_DATA_DIR")
	if root == "" {
		root = filepath.Join(dataDir, "codex")
	}
	return &codexAppServer{
		home: filepath.Join(root, "home"), workspace: filepath.Join(root, "workspace"),
		waiters: make(map[uint64]chan codexMessage), events: make(chan codexMessage, 256),
	}
}

func (c *codexAppServer) ensure(ctx context.Context) error {
	executable := codexExecutable()
	if executable == "" {
		return fmt.Errorf("Codex CLI not found on the server")
	}
	c.startMu.Lock()
	defer c.startMu.Unlock()
	if c.started {
		return c.startErr
	}
	c.started = true
	root := filepath.Dir(c.home)
	if err := os.MkdirAll(root, 0700); err != nil {
		c.startErr = err
		return err
	}
	if err := protectCodexRoot(root); err != nil {
		c.startErr = err
		return err
	}
	if os.Geteuid() == 0 {
		if err := os.Chmod(root, 0711); err != nil {
			c.startErr = err
			return err
		}
	}
	for _, dir := range []string{c.home, c.workspace} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			c.startErr = err
			return err
		}
		if err := os.Chmod(dir, 0700); err != nil {
			c.startErr = err
			return err
		}
		if os.Geteuid() == 0 {
			if err := os.Chown(dir, 10001, 10001); err != nil {
				c.startErr = err
				return err
			}
		}
	}
	if os.Geteuid() == 0 {
		if err := filepath.WalkDir(c.home, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlink in Codex credential directory")
			}
			if err := os.Chown(path, 10001, 10001); err != nil {
				return err
			}
			mode := os.FileMode(0600)
			if entry.IsDir() {
				mode = 0700
			}
			return os.Chmod(path, mode)
		}); err != nil {
			c.startErr = err
			return err
		}
	}
	cmd := exec.Command(executable, "app-server")
	cmd.Dir = c.workspace
	cmd.Env = append(os.Environ(), "HOME="+c.home, "CODEX_HOME="+c.home, "USER=codexrunner")
	configureRunner(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		c.startErr = err
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		c.startErr = err
		return err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		c.startErr = fmt.Errorf("start Codex app-server: %w", err)
		return c.startErr
	}
	c.mu.Lock()
	c.cmd, c.in = cmd, in
	c.mu.Unlock()
	go c.readLoop(out)
	go func() {
		_ = cmd.Wait()
		c.mu.Lock()
		for id, ch := range c.waiters {
			delete(c.waiters, id)
			close(ch)
		}
		c.mu.Unlock()
	}()
	initCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if _, err := c.call(initCtx, "initialize", map[string]any{"clientInfo": map[string]string{
		"name": "pulsermm", "title": "PulseRMM", "version": "1.0.0",
	}, "capabilities": map[string]any{"experimentalApi": true}}); err != nil {
		c.startErr = err
		return err
	}
	if err := c.notify("initialized", map[string]any{}); err != nil {
		c.startErr = err
		return err
	}
	return nil
}

func (c *codexAppServer) readLoop(out io.Reader) {
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var msg codexMessage
		if json.Unmarshal(scanner.Bytes(), &msg) != nil {
			continue
		}
		if msg.ID != nil {
			c.mu.Lock()
			ch := c.waiters[*msg.ID]
			delete(c.waiters, *msg.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- msg
				close(ch)
			}
			continue
		}
		select {
		case c.events <- msg:
		default:
			select {
			case <-c.events:
			default:
			}
			select {
			case c.events <- msg:
			default:
			}
		}
	}
}

func (c *codexAppServer) notify(method string, params any) error {
	msg, err := json.Marshal(map[string]any{"method": method, "params": params})
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.mu.Lock()
	in := c.in
	c.mu.Unlock()
	if in == nil {
		return errors.New("Codex app-server is unavailable")
	}
	_, err = in.Write(append(msg, '\n'))
	return err
}

func (c *codexAppServer) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.seq.Add(1)
	msg, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	ch := make(chan codexMessage, 1)
	c.mu.Lock()
	c.waiters[id] = ch
	in := c.in
	c.mu.Unlock()
	if in == nil {
		return nil, errors.New("Codex app-server is unavailable")
	}
	c.writeMu.Lock()
	_, err = in.Write(append(msg, '\n'))
	c.writeMu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.waiters, id)
		c.mu.Unlock()
		return nil, err
	}
	select {
	case response, ok := <-ch:
		if !ok {
			return nil, errors.New("Codex app-server stopped")
		}
		if len(response.Error) != 0 && string(response.Error) != "null" {
			var detail struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(response.Error, &detail)
			if detail.Message == "" {
				detail.Message = "request failed"
			}
			return nil, fmt.Errorf("Codex app-server: %s", detail.Message)
		}
		return response.Result, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.waiters, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (c *codexAppServer) loginStart(ctx context.Context) (map[string]string, error) {
	if err := c.ensure(ctx); err != nil {
		return nil, err
	}
	raw, err := c.call(ctx, "account/login/start", map[string]any{"type": "chatgptDeviceCode"})
	if err != nil {
		return nil, err
	}
	var result struct {
		LoginID         string `json:"loginId"`
		VerificationURL string `json:"verificationUrl"`
		UserCode        string `json:"userCode"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return map[string]string{"login_id": result.LoginID, "verification_url": result.VerificationURL, "user_code": result.UserCode}, nil
}

func (c *codexAppServer) status(ctx context.Context) (map[string]any, error) {
	if err := c.ensure(ctx); err != nil {
		return map[string]any{"configured": false, "available": false}, err
	}
	raw, err := c.call(ctx, "account/read", map[string]any{"refreshToken": false})
	if err != nil {
		return nil, err
	}
	var response struct {
		Account *struct {
			Type     string `json:"type"`
			Email    string `json:"email"`
			PlanType string `json:"planType"`
		} `json:"account"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, err
	}
	result := map[string]any{"available": true, "configured": response.Account != nil && response.Account.Type == "chatgpt"}
	if response.Account != nil {
		result["email"] = response.Account.Email
		result["plan_type"] = response.Account.PlanType
	}
	return result, nil
}

func (c *codexAppServer) logout(ctx context.Context) error {
	if err := c.ensure(ctx); err != nil {
		return err
	}
	_, err := c.call(ctx, "account/logout", map[string]any{})
	return err
}

func (c *codexAppServer) models(ctx context.Context) ([]string, error) {
	if err := c.ensure(ctx); err != nil {
		return nil, err
	}
	status, err := c.status(ctx)
	if err != nil {
		return nil, err
	}
	if status["configured"] != true {
		return nil, errors.New("Sign in with ChatGPT before listing account models")
	}
	raw, err := c.call(ctx, "model/list", map[string]any{"limit": 200, "includeHidden": false})
	if err != nil {
		return nil, err
	}
	var response struct {
		Data []struct {
			Model  string `json:"model"`
			ID     string `json:"id"`
			Hidden bool   `json:"hidden"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(response.Data))
	for _, item := range response.Data {
		model := item.Model
		if model == "" {
			model = item.ID
		}
		if !item.Hidden && modelName.MatchString(model) {
			models = append(models, model)
		}
	}
	return models, nil
}

func (c *codexAppServer) complete(ctx context.Context, model, instructions, input, screenshot string) (string, error) {
	if err := c.ensure(ctx); err != nil {
		return "", err
	}
	status, err := c.status(ctx)
	if err != nil || status["configured"] != true {
		if err != nil {
			return "", err
		}
		return "", errors.New("Sign in with ChatGPT in Settings before using the Codex provider")
	}
	c.turnMu.Lock()
	defer c.turnMu.Unlock()
	threadRaw, err := c.call(ctx, "thread/start", map[string]any{
		"model": model, "cwd": c.workspace, "approvalPolicy": "never", "permissions": ":read-only", "ephemeral": true, "config": map[string]any{"features.shell_tool": false, "features.unified_exec": false, "web_search": "disabled"},
	})
	if err != nil {
		return "", err
	}
	var thread struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if err := json.Unmarshal(threadRaw, &thread); err != nil || thread.Thread.ID == "" {
		return "", errors.New("Codex returned no conversation ID")
	}
	for len(c.events) > 0 {
		<-c.events
	}
	items := []map[string]string{{"type": "text", "text": instructions + "\n\n" + input}}
	if screenshot != "" {
		items = append(items, map[string]string{"type": "image", "url": screenshot})
	}
	turnRaw, err := c.call(ctx, "turn/start", map[string]any{
		"threadId": thread.Thread.ID,
		"input":    items,
		"cwd":      c.workspace, "approvalPolicy": "never", "permissions": ":read-only", "model": model,
	})
	if err != nil {
		return "", err
	}
	var ack struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if err := json.Unmarshal(turnRaw, &ack); err != nil || ack.Turn.ID == "" {
		return "", errors.New("Codex returned no turn ID")
	}
	var output strings.Builder
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case event := <-c.events:
			if event.Method == "item/agentMessage/delta" {
				var params struct {
					ThreadID string `json:"threadId"`
					Delta    string `json:"delta"`
				}
				if json.Unmarshal(event.Params, &params) == nil && params.ThreadID == thread.Thread.ID {
					output.WriteString(params.Delta)
				}
			}
			if event.Method == "item/completed" {
				var params struct {
					ThreadID string `json:"threadId"`
					TurnID   string `json:"turnId"`
					Item     struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"item"`
				}
				if json.Unmarshal(event.Params, &params) == nil && params.ThreadID == thread.Thread.ID && params.TurnID == ack.Turn.ID && params.Item.Type == "agentMessage" && params.Item.Text != "" {
					output.Reset()
					output.WriteString(params.Item.Text)
				}
			}
			if event.Method == "turn/completed" {
				var params struct {
					ThreadID string `json:"threadId"`
					Turn     struct {
						ID     string `json:"id"`
						Status string `json:"status"`
						Error  struct {
							Message string `json:"message"`
						} `json:"error"`
					} `json:"turn"`
				}
				if json.Unmarshal(event.Params, &params) == nil && params.ThreadID == thread.Thread.ID && params.Turn.ID == ack.Turn.ID {
					if params.Turn.Status != "completed" {
						return "", fmt.Errorf("Codex turn %s: %s", params.Turn.Status, params.Turn.Error.Message)
					}
					if strings.TrimSpace(output.String()) == "" {
						return "", errors.New("Codex returned no analysis")
					}
					return strings.TrimSpace(output.String()), nil
				}
			}
		}
	}
}

func runConfiguredAI(ctx context.Context, settings platformValues, instructions, input string, maxOutput int, images ...string) (string, error) {
	screenshot := ""
	if len(images) > 0 {
		screenshot = images[0]
	}
	if localEndpoint(settings.Provider) != "" {
		return localChat(ctx, settings, instructions, input, maxOutput, screenshot)
	}
	if settings.Provider == "codex" {
		if settings.Codex == nil {
			return "", errors.New("Codex provider is unavailable")
		}
		return settings.Codex.complete(ctx, settings.Model, instructions, input, screenshot)
	}
	if settings.OpenAIKey == "" {
		return "", errors.New("OpenAI API key is not configured")
	}
	model := settings.Model
	if model == "" {
		model = "gpt-4.1-mini"
	}
	var content any = input
	if screenshot != "" {
		content = []any{map[string]any{"role": "user", "content": []any{map[string]string{"type": "input_text", "text": input}, map[string]string{"type": "input_image", "image_url": screenshot}}}}
	}
	body, err := json.Marshal(map[string]any{"model": model, "store": false, "max_output_tokens": maxOutput, "instructions": instructions, "input": content})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+settings.OpenAIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OpenAI Responses API returned HTTP %d", resp.StatusCode)
	}
	var result map[string]any
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&result) != nil {
		return "", errors.New("invalid OpenAI response")
	}
	text := collectOutputText(result)
	if strings.TrimSpace(text) == "" {
		return "", errors.New("OpenAI response contained no text")
	}
	return text, nil
}
