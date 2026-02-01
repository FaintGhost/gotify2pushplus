package main

import (
  "bytes"
  "context"
  "encoding/json"
  "errors"
  "fmt"
  "io"
  "log"
  "net/http"
  "net/url"
  "strconv"
  "strings"
  "sync"
  "time"

  "github.com/gin-gonic/gin"
  "github.com/gotify/plugin-api"
  "github.com/gorilla/websocket"
)

const (
  defaultChannel          = "wechat"
  defaultEndpoint         = "http://www.pushplus.plus/send"
  defaultTimeoutSeconds   = 10
  defaultPollSeconds      = 5
  defaultReconnectSeconds = 5
  defaultMessagesPath     = "/message"
  defaultStreamPath       = "/stream"
  defaultSinceParam       = "since"
  defaultLimit            = 50
  defaultAuthHeader       = "X-Gotify-Key"
  maxResponseBodySize     = 4096
  wsReadDeadlineSeconds   = 60
  wsPingPeriodSeconds     = 30
)

// GetGotifyPluginInfo returns gotify plugin info.
func GetGotifyPluginInfo() plugin.Info {
  return plugin.Info{
    Name:        "pushplus forwarder",
    ModulePath:  "github.com/FaintGhost/gotify2pushplus",
    Author:      "FaintGhost",
    Website:     "https://github.com/FaintGhost/gotify2pushplus",
    Description: "Forward messages to pushplus via webhook",
  }
}

type Plugin struct {
  basePath       string
  httpClient     *http.Client
  storageHandler plugin.StorageHandler

  mu       sync.RWMutex
  config   *Config
  stopCh   chan struct{}
  stopOnce sync.Once
  running  bool
}

type Config struct {
  Token            string `yaml:"token"`
  Channel          string `yaml:"channel"`
  Endpoint         string `yaml:"endpoint"`
  TimeoutSeconds   int    `yaml:"timeoutSeconds"`
  GotifyBaseURL    string `yaml:"gotifyBaseURL"`
  ClientToken      string `yaml:"clientToken"`
  UseWebSocket     bool   `yaml:"useWebSocket"`
  PollSeconds      int    `yaml:"pollSeconds"`
  ReconnectSeconds int    `yaml:"reconnectSeconds"`
}

// DefaultConfig implements plugin.Configurer.
func (p *Plugin) DefaultConfig() interface{} {
  return &Config{
    Token:            "",
    Channel:          defaultChannel,
    Endpoint:         defaultEndpoint,
    TimeoutSeconds:   defaultTimeoutSeconds,
    GotifyBaseURL:    "",
    ClientToken:      "",
    UseWebSocket:     true,
    PollSeconds:      defaultPollSeconds,
    ReconnectSeconds: defaultReconnectSeconds,
  }
}

// ValidateAndSetConfig implements plugin.Configurer.
func (p *Plugin) ValidateAndSetConfig(c interface{}) error {
  cfg := c.(*Config)
  if cfg.TimeoutSeconds <= 0 {
    return errors.New("timeoutSeconds must be > 0")
  }
  if cfg.Endpoint == "" {
    cfg.Endpoint = defaultEndpoint
  }
  if _, err := url.ParseRequestURI(cfg.Endpoint); err != nil {
    return fmt.Errorf("invalid endpoint: %w", err)
  }
  if cfg.Channel == "" {
    cfg.Channel = defaultChannel
  }
  if cfg.PollSeconds <= 0 {
    cfg.PollSeconds = defaultPollSeconds
  }
  if cfg.ReconnectSeconds <= 0 {
    cfg.ReconnectSeconds = defaultReconnectSeconds
  }
  if cfg.GotifyBaseURL != "" {
    if _, err := url.ParseRequestURI(cfg.GotifyBaseURL); err != nil {
      return fmt.Errorf("invalid gotifyBaseURL: %w", err)
    }
  }

  p.mu.Lock()
  p.config = cfg
  p.httpClient = &http.Client{Timeout: time.Duration(cfg.TimeoutSeconds) * time.Second}
  p.mu.Unlock()
  return nil
}

// Enable implements plugin.Plugin.
func (p *Plugin) Enable() error {
  p.mu.Lock()
  defer p.mu.Unlock()

  if p.httpClient == nil {
    p.httpClient = &http.Client{Timeout: time.Duration(defaultTimeoutSeconds) * time.Second}
  }
  if p.config == nil {
    p.config = p.DefaultConfig().(*Config)
  }

  // 安全关闭之前的 goroutine
  if p.running && p.stopCh != nil {
    close(p.stopCh)
  }

  p.stopCh = make(chan struct{})
  p.stopOnce = sync.Once{}
  p.running = true

  if p.config.UseWebSocket {
    go p.streamMessages()
  } else {
    go p.pollMessages()
  }
  return nil
}

// Disable implements plugin.Plugin.
func (p *Plugin) Disable() error {
  p.mu.Lock()
  defer p.mu.Unlock()

  if p.running && p.stopCh != nil {
    p.stopOnce.Do(func() {
      close(p.stopCh)
    })
    p.running = false
  }
  return nil
}

// SetStorageHandler implements plugin.Storager.
func (p *Plugin) SetStorageHandler(h plugin.StorageHandler) {
  p.storageHandler = h
}

// RegisterWebhook implements plugin.Webhooker.
func (p *Plugin) RegisterWebhook(basePath string, mux *gin.RouterGroup) {
  p.basePath = basePath

  mux.POST("/pushplus", func(c *gin.Context) {
    var req ForwardRequest
    if err := c.ShouldBindJSON(&req); err != nil {
      c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
      return
    }
    if req.Title == "" && req.Content == "" {
      c.JSON(http.StatusBadRequest, gin.H{"error": "title or content required"})
      return
    }

    // 填充默认值以通过 forwardToPushplus 校验
    if req.Title == "" {
      req.Title = "Notification"
    }
    if req.Content == "" {
      req.Content = req.Title
    }

    ctx, cancel := context.WithTimeout(c.Request.Context(), time.Duration(defaultTimeoutSeconds)*time.Second)
    defer cancel()

    if err := p.forwardToPushplus(ctx, req); err != nil {
      c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
      return
    }

    c.JSON(http.StatusOK, gin.H{"status": "ok"})
  })
}

// GetDisplay implements plugin.Displayer.
func (p *Plugin) GetDisplay(location *url.URL) string {
  baseLocation := &url.URL{Path: p.basePath}
  if location != nil {
    baseLocation.Scheme = location.Scheme
    baseLocation.Host = location.Host
  }
  hookURL := baseLocation.ResolveReference(&url.URL{Path: "pushplus"})
  return fmt.Sprintf(`Use webhook URL: %s

POST JSON: {"title":"...", "content":"..."}

token/channel are required and should be set in plugin config. You can also override them per request with {"token":"...","channel":"..."}.

Auto forward uses gotifyBaseURL + clientToken.`, hookURL.String())
}

type ForwardRequest struct {
  Title   string `json:"title"`
  Content string `json:"content"`
  Token   string `json:"token"`
  Channel string `json:"channel"`
}

type pushplusPayload struct {
  Token   string `json:"token"`
  Title   string `json:"title"`
  Content string `json:"content"`
  Channel string `json:"channel"`
}

type storedState struct {
  LastID int `json:"last_id"`
}

type gotifyMessage struct {
  ID       int    `json:"id"`
  Title    string `json:"title"`
  Message  string `json:"message"`
  Priority int    `json:"priority"`
}

type gotifyMessagePage struct {
  Messages []gotifyMessage `json:"messages"`
}

func (p *Plugin) getConfig() *Config {
  p.mu.RLock()
  defer p.mu.RUnlock()
  return p.config
}

func (p *Plugin) getHTTPClient() *http.Client {
  p.mu.RLock()
  defer p.mu.RUnlock()
  return p.httpClient
}

func (p *Plugin) forwardToPushplus(ctx context.Context, req ForwardRequest) error {
  cfg := p.getConfig()
  if cfg == nil {
    return errors.New("config not initialized")
  }

  if req.Title == "" || req.Content == "" {
    return errors.New("title and content are required")
  }

  token := cfg.Token
  if req.Token != "" {
    token = req.Token
  }
  if token == "" {
    return errors.New("token is required")
  }

  channel := cfg.Channel
  if req.Channel != "" {
    channel = req.Channel
  }
  if channel == "" {
    return errors.New("channel is required")
  }

  payload := pushplusPayload{
    Token:   token,
    Title:   req.Title,
    Content: req.Content,
    Channel: channel,
  }

  body, err := json.Marshal(payload)
  if err != nil {
    return err
  }

  httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Endpoint, bytes.NewReader(body))
  if err != nil {
    return err
  }
  httpReq.Header.Set("Content-Type", "application/json")

  client := p.getHTTPClient()
  if client == nil {
    return errors.New("http client not initialized")
  }

  resp, err := client.Do(httpReq)
  if err != nil {
    return err
  }
  defer resp.Body.Close()

  if resp.StatusCode < 200 || resp.StatusCode >= 300 {
    respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodySize))
    return fmt.Errorf("pushplus http %d: %s", resp.StatusCode, string(respBody))
  }

  return nil
}

func (p *Plugin) pollMessages() {
  cfg := p.getConfig()
  pollInterval := defaultPollSeconds
  if cfg != nil && cfg.PollSeconds > 0 {
    pollInterval = cfg.PollSeconds
  }

  ticker := time.NewTicker(time.Duration(pollInterval) * time.Second)
  defer ticker.Stop()

  lastID := p.loadLastID()

  for {
    select {
    case <-p.stopCh:
      return
    case <-ticker.C:
      ctx, cancel := context.WithTimeout(context.Background(), time.Duration(defaultTimeoutSeconds)*time.Second)
      newLastID, err := p.fetchAndForward(ctx, lastID)
      cancel()

      if err != nil {
        log.Printf("poll error: %v", err)
        continue
      }
      if newLastID > lastID {
        lastID = newLastID
        p.saveLastID(lastID)
      }
    }
  }
}

func (p *Plugin) fetchAndForward(ctx context.Context, lastID int) (int, error) {
  cfg := p.getConfig()
  if cfg == nil {
    return lastID, errors.New("config not initialized")
  }
  if !p.hasGotifyConfig() {
    return lastID, errors.New("gotify config not ready")
  }

  base, err := url.Parse(cfg.GotifyBaseURL)
  if err != nil {
    return lastID, err
  }
  base.Path = defaultMessagesPath

  q := base.Query()
  q.Set(defaultSinceParam, strconv.Itoa(lastID))
  q.Set("limit", strconv.Itoa(defaultLimit))
  base.RawQuery = q.Encode()

  req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
  if err != nil {
    return lastID, err
  }
  req.Header.Set(defaultAuthHeader, cfg.ClientToken)

  client := p.getHTTPClient()
  if client == nil {
    return lastID, errors.New("http client not initialized")
  }

  resp, err := client.Do(req)
  if err != nil {
    return lastID, err
  }
  defer resp.Body.Close()

  if resp.StatusCode < 200 || resp.StatusCode >= 300 {
    respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodySize))
    return lastID, fmt.Errorf("gotify http %d: %s", resp.StatusCode, string(respBody))
  }

  var page gotifyMessagePage
  if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
    return lastID, err
  }

  maxID := lastID
  for _, m := range page.Messages {
    if m.ID > maxID {
      maxID = m.ID
    }
    title := m.Title
    if title == "" {
      title = "Gotify"
    }
    if err := p.forwardToPushplus(ctx, ForwardRequest{
      Title:   title,
      Content: m.Message,
    }); err != nil {
      log.Printf("forward error (id=%d): %v", m.ID, err)
    }
  }

  return maxID, nil
}

func (p *Plugin) loadLastID() int {
  if p.storageHandler == nil {
    return 0
  }
  data, err := p.storageHandler.Load()
  if err != nil || len(data) == 0 {
    return 0
  }
  var st storedState
  if err := json.Unmarshal(data, &st); err != nil {
    log.Printf("failed to unmarshal stored state: %v", err)
    return 0
  }
  return st.LastID
}

func (p *Plugin) saveLastID(id int) {
  if p.storageHandler == nil {
    return
  }
  data, err := json.Marshal(storedState{LastID: id})
  if err != nil {
    log.Printf("failed to marshal state: %v", err)
    return
  }
  if err := p.storageHandler.Save(data); err != nil {
    log.Printf("failed to save state: %v", err)
  }
}

func (p *Plugin) streamMessages() {
  lastID := p.loadLastID()

  for {
    select {
    case <-p.stopCh:
      return
    default:
    }

    if !p.hasGotifyConfig() {
      log.Printf("gotify config not ready, waiting...")
      p.sleepReconnect()
      continue
    }

    wsURL, err := p.buildStreamURL()
    if err != nil {
      log.Printf("stream url error: %v", err)
      p.sleepReconnect()
      continue
    }

    cfg := p.getConfig()
    header := http.Header{}
    header.Set(defaultAuthHeader, cfg.ClientToken)

    conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
    if err != nil {
      log.Printf("stream dial error: %v", err)
      p.sleepReconnect()
      continue
    }

    // 设置 pong handler
    conn.SetPongHandler(func(string) error {
      return conn.SetReadDeadline(time.Now().Add(wsReadDeadlineSeconds * time.Second))
    })

    // 启动 ping goroutine
    pingDone := make(chan struct{})
    go p.pingLoop(conn, pingDone)

    lastID = p.readMessages(conn, lastID)

    close(pingDone)
    _ = conn.Close()

    select {
    case <-p.stopCh:
      return
    default:
      p.sleepReconnect()
    }
  }
}

func (p *Plugin) pingLoop(conn *websocket.Conn, done chan struct{}) {
  ticker := time.NewTicker(wsPingPeriodSeconds * time.Second)
  defer ticker.Stop()

  for {
    select {
    case <-done:
      return
    case <-p.stopCh:
      return
    case <-ticker.C:
      if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
        log.Printf("ping error: %v", err)
        return
      }
    }
  }
}

func (p *Plugin) readMessages(conn *websocket.Conn, lastID int) int {
  for {
    select {
    case <-p.stopCh:
      return lastID
    default:
    }

    // 设置读取超时，允许定期检查 stopCh
    _ = conn.SetReadDeadline(time.Now().Add(wsReadDeadlineSeconds * time.Second))

    var msg gotifyMessage
    if err := conn.ReadJSON(&msg); err != nil {
      if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
        log.Printf("websocket closed normally")
      } else if !errors.Is(err, context.DeadlineExceeded) {
        log.Printf("stream read error: %v", err)
      }
      return lastID
    }

    if msg.ID <= lastID {
      continue
    }

    title := msg.Title
    if title == "" {
      title = "Gotify"
    }

    ctx, cancel := context.WithTimeout(context.Background(), time.Duration(defaultTimeoutSeconds)*time.Second)
    if err := p.forwardToPushplus(ctx, ForwardRequest{
      Title:   title,
      Content: msg.Message,
    }); err != nil {
      log.Printf("forward error (id=%d): %v", msg.ID, err)
      cancel()
      continue
    }
    cancel()

    lastID = msg.ID
    p.saveLastID(lastID)
  }
}

func (p *Plugin) buildStreamURL() (string, error) {
  cfg := p.getConfig()
  if cfg == nil {
    return "", errors.New("config not initialized")
  }

  base, err := url.Parse(cfg.GotifyBaseURL)
  if err != nil {
    return "", err
  }
  base.Path = defaultStreamPath

  if base.Scheme == "http" {
    base.Scheme = "ws"
  } else if base.Scheme == "https" {
    base.Scheme = "wss"
  } else if !strings.HasPrefix(base.Scheme, "ws") {
    return "", fmt.Errorf("invalid gotifyBaseURL scheme: %s", base.Scheme)
  }

  return base.String(), nil
}

func (p *Plugin) sleepReconnect() {
  cfg := p.getConfig()
  reconnectSeconds := defaultReconnectSeconds
  if cfg != nil && cfg.ReconnectSeconds > 0 {
    reconnectSeconds = cfg.ReconnectSeconds
  }

  select {
  case <-p.stopCh:
    return
  case <-time.After(time.Duration(reconnectSeconds) * time.Second):
  }
}

func (p *Plugin) hasGotifyConfig() bool {
  cfg := p.getConfig()
  if cfg == nil {
    return false
  }
  if cfg.GotifyBaseURL == "" || cfg.ClientToken == "" {
    return false
  }
  // URL 已在 ValidateAndSetConfig 中验证，无需重复解析
  return true
}

// NewGotifyPluginInstance creates a plugin instance for a user context.
func NewGotifyPluginInstance(ctx plugin.UserContext) plugin.Plugin {
  _ = ctx
  return &Plugin{}
}

func main() {
  panic("this should be built as go plugin")
}
