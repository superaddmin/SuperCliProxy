// Package common provides shared OAuth infrastructure used across all auth providers.
//
// The key component is CallbackDirector — a singleton HTTP server that receives
// OAuth redirects from authorization providers on a single OS-assigned port and
// routes them to the correct provider using the OAuth state parameter. This
// eliminates per-provider fixed-port callback forwarders and allows zero-conf
// port allocation.
package common

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

// SessionResolver resolves an OAuth state parameter to its provider name.
// Returns (provider, found). Only pending (uncompleted) sessions should
// return found=true.
type SessionResolver func(state string) (provider string, found bool)

// CallbackFileWriter persists an OAuth callback into a file so the goroutine
// waiting for the callback can pick it up.
// Parameters: (authDir, provider, state, code, errorMessage) -> (filePath, error)
type CallbackFileWriter func(authDir, provider, state, code, errorMessage string) (string, error)

// CallbackDirectorConfig configures the CallbackDirector behaviour.
type CallbackDirectorConfig struct {
	// AuthDir is the directory where .oauth-* callback files are written.
	AuthDir string

	// SessionResolver maps state -> provider. Only pending sessions
	// should resolve; completed or errored sessions should return false.
	SessionResolver SessionResolver

	// CallbackFileWriter writes the callback file. This delegates to
	// the management package's WriteOAuthCallbackFile so the callback
	// file format is identical to the existing mechanism.
	CallbackFileWriter CallbackFileWriter

	// ReadHeaderTimeout limits how long the server waits for the request
	// headers. Default 10s when zero.
	ReadHeaderTimeout time.Duration
}

func (c *CallbackDirectorConfig) resolveDefaults() {
	if c.ReadHeaderTimeout <= 0 {
		c.ReadHeaderTimeout = 10 * time.Second
	}
}

func (c *CallbackDirectorConfig) validate() error {
	if c.AuthDir == "" {
		return fmt.Errorf("callback director: AuthDir is required")
	}
	if c.SessionResolver == nil {
		return fmt.Errorf("callback director: SessionResolver is required")
	}
	if c.CallbackFileWriter == nil {
		return fmt.Errorf("callback director: CallbackFileWriter is required")
	}
	return nil
}

// CallbackDirectorState represents the lifecycle state of the Director.
type CallbackDirectorState int

const (
	DirectorStateStopped  CallbackDirectorState = 0
	DirectorStateRunning  CallbackDirectorState = 1
	DirectorStateClosing  CallbackDirectorState = 2
)

// CallbackDirector is a singleton HTTP server that receives OAuth callbacks
// from authorization providers. It uses the OAuth state parameter to route
// each callback to the correct provider and writes the result into a file
// that the waiting goroutine picks up.
//
// Lifecycle: started once at server initialisation, shut down once at
// server shutdown. Not used in CLI mode.
//
// Concurrency: all exported methods are goroutine-safe.
type CallbackDirector struct {
	config   CallbackDirectorConfig
	server   *http.Server
	listener net.Listener
	port     int
	state    CallbackDirectorState
	mu       sync.RWMutex
	doneCh   chan struct{} // closed when server.Serve returns
}

// NewCallbackDirector creates a new CallbackDirector.
// Panics on invalid config (fail-fast — misconfiguration must surface at startup).
func NewCallbackDirector(config CallbackDirectorConfig) *CallbackDirector {
	config.resolveDefaults()
	if err := config.validate(); err != nil {
		panic(err)
	}
	return &CallbackDirector{
		config: config,
		state:  DirectorStateStopped,
		doneCh: make(chan struct{}),
	}
}

// Start binds to a OS-assigned port and begins serving.
// Returns the allocated port number. Safe to call once; subsequent calls
// return ErrAlreadyStarted.
func (d *CallbackDirector) Start() (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.state != DirectorStateStopped {
		return 0, fmt.Errorf("callback director: already started (state=%d)", d.state)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("callback director: listen failed: %w", err)
	}

	d.port = listener.Addr().(*net.TCPAddr).Port
	d.listener = listener
	d.state = DirectorStateRunning

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", d.handleCallback)

	d.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: d.config.ReadHeaderTimeout,
	}

	go d.serveLocked(listener)

	log.Infof("Callback Director started on 127.0.0.1:%d", d.port)
	return d.port, nil
}

func (d *CallbackDirector) serveLocked(l net.Listener) {
	defer close(d.doneCh)
	if err := d.server.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Errorf("Callback Director serve error: %v", err)
	}
}

// Shutdown gracefully stops the HTTP server and waits for it to finish.
// After shutdown, Start may be called again.
func (d *CallbackDirector) Shutdown(ctx context.Context) error {
	d.mu.Lock()
	if d.state != DirectorStateRunning {
		d.mu.Unlock()
		return nil
	}
	d.state = DirectorStateClosing
	d.mu.Unlock()

	err := d.server.Shutdown(ctx)

	<-d.doneCh

	d.mu.Lock()
	d.state = DirectorStateStopped
	d.port = 0
	d.listener = nil
	d.server = nil
	d.mu.Unlock()

	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("callback director shutdown: %w", err)
	}
	return nil
}

// Port returns the listening port, or 0 if not started.
func (d *CallbackDirector) Port() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.port
}

// RedirectURI returns the full callback URL in the form
// http://127.0.0.1:{port}/callback. Returns "http://127.0.0.1:0/callback"
// if not started.
func (d *CallbackDirector) RedirectURI() string {
	return fmt.Sprintf("http://127.0.0.1:%d/callback", d.Port())
}

// handleCallback is the HTTP handler for the /callback endpoint.
//
// Flow:
//  1. Extract code, state, error from query parameters
//  2. Resolve state -> provider via SessionResolver
//  3. Write .oauth-{provider}-{state}.oauth via CallbackFileWriter
//  4. Render success/error HTML page
func (d *CallbackDirector) handleCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		d.renderError(w, "Method not allowed")
		return
	}

	query := r.URL.Query()
	code := query.Get("code")
	state := query.Get("state")
	errorParam := query.Get("error")
	if errorParam == "" {
		errorParam = query.Get("error_description")
	}

	// ── Error callback ──────────────────────────────────────────
	// Try to resolve the provider so the waiting goroutine receives
	// the error and can abort cleanly instead of timing out.
	if errorParam != "" {
		if state != "" {
			provider, _ := d.config.SessionResolver(state)
			d.writeCallback(state, provider, "", errorParam)
		}
		d.renderError(w, errorParam)
		return
	}

	// ── Validation ──────────────────────────────────────────────
	if state == "" {
		d.renderError(w, "Missing state parameter")
		return
	}

	provider, found := d.config.SessionResolver(state)
	if !found {
		log.Warnf("Callback Director: unknown state=%q (expired, completed, or invalid)", truncateState(state))
		d.renderMessage(w, "Authentication session expired or invalid. Please start again.")
		return
	}

	d.writeCallback(state, provider, code, "")
	d.renderSuccess(w)
}

func (d *CallbackDirector) writeCallback(state, provider, code, errorMessage string) {
	if state == "" {
		return
	}
	if _, err := d.config.CallbackFileWriter(d.config.AuthDir, provider, state, code, errorMessage); err != nil {
		log.Warnf("Callback Director: write callback file failed for state=%q: %v", truncateState(state), err)
	}
}

// ── HTTP response helpers ──────────────────────────────────────

func (d *CallbackDirector) renderSuccess(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(callbackSuccessHTML))
}

func (d *CallbackDirector) renderError(w http.ResponseWriter, errMsg string) {
	escaped := html.EscapeString(errMsg)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(fmt.Sprintf(errorHTMLTemplate, escaped)))
}

func (d *CallbackDirector) renderMessage(w http.ResponseWriter, msg string) {
	escaped := html.EscapeString(msg)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(fmt.Sprintf(messageHTMLTemplate, escaped)))
}

// truncateState limits state length in log output to prevent log injection.
func truncateState(state string) string {
	if len(state) > 16 {
		return state[:16] + "..."
	}
	return state
}

// ── HTML templates ─────────────────────────────────────────────

const callbackSuccessHTML = `<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>Authentication successful</title>
  <script>setTimeout(function(){window.close();},5000);</script>
  <style>
    body{font-family:-apple-system,sans-serif;display:flex;justify-content:center;
         align-items:center;min-height:100vh;margin:0;background:#f5f5f5;}
    .card{background:#fff;padding:2rem;border-radius:8px;box-shadow:0 2px 8px
          rgba(0,0,0,.1);text-align:center;}
    h1{color:#22c55e;}
  </style>
</head>
<body>
  <div class="card">
    <h1>✓ Authentication successful!</h1>
    <p>You can close this window.</p>
    <p>This window will close automatically in 5 seconds.</p>
  </div>
</body>
</html>`

const errorHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>Authentication failed</title>
  <style>
    body{font-family:-apple-system,sans-serif;display:flex;justify-content:center;
         align-items:center;min-height:100vh;margin:0;background:#f5f5f5;}
    .card{background:#fff;padding:2rem;border-radius:8px;box-shadow:0 2px 8px
          rgba(0,0,0,.1);text-align:center;max-width:480px;}
    h1{color:#ef4444;}
    pre{background:#f8f8f8;padding:.5rem;border-radius:4px;overflow-x:auto;}
  </style>
</head>
<body>
  <div class="card">
    <h1>✗ Authentication failed</h1>
    <pre>%s</pre>
    <p>Please close this window and try again.</p>
  </div>
</body>
</html>`

const messageHTMLTemplate = `<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>Authentication</title>
  <style>
    body{font-family:-apple-system,sans-serif;display:flex;justify-content:center;
         align-items:center;min-height:100vh;margin:0;background:#f5f5f5;}
    .card{background:#fff;padding:2rem;border-radius:8px;box-shadow:0 2px 8px
          rgba(0,0,0,.1);text-align:center;max-width:480px;}
  </style>
</head>
<body>
  <div class="card">
    <p>%s</p>
  </div>
</body>
</html>`
