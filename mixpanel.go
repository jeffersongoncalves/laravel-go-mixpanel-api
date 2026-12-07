// Package mixpanel is a Mixpanel API client for Laravel for Go: ingestion (track events, set
// profiles) and the query APIs (insights, funnels, retention, raw export).
package mixpanel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
)

const (
	ingestionURL = "https://api.mixpanel.com"
	queryURL     = "https://mixpanel.com/api/2.0"
	exportURL    = "https://data.mixpanel.com/api/2.0"
)

// MissingError is a call whose credential is not configured.
type MissingError struct{ What string } // "token", "API key and secret" or "project ID"

func (e *MissingError) Error() string {
	return fmt.Sprintf("mixpanel: Mixpanel %s is required for this operation", e.What)
}

// APIError is an error status from Mixpanel, with the raw body.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("mixpanel: Mixpanel API error (%d): %s", e.Status, e.Body)
}

// Result is a Mixpanel answer (nil when the body is not JSON).
type Result = any

// Config holds the package settings. Empty means not set.
type Config struct {
	Token     string // MIXPANEL_TOKEN, project token for ingestion
	APIKey    string // MIXPANEL_API_KEY, service account user or API key for queries
	Secret    string // MIXPANEL_SECRET, service account secret for queries
	ProjectID string // MIXPANEL_PROJECT_ID, needed by insights
}

// Mixpanel is the Mixpanel API client.
type Mixpanel struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *Mixpanel {
	var cfg Config
	for _, c := range configure {
		c(&cfg)
	}
	return &Mixpanel{configure: configure, config: cfg}
}

// WithConfig returns a client for cfg (for use without registering the package).
func WithConfig(cfg Config) *Mixpanel { return &Mixpanel{config: cfg} }

// Register reads MIXPANEL_*.
func (m *Mixpanel) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Token:     env.String("MIXPANEL_TOKEN", ""),
		APIKey:    env.String("MIXPANEL_API_KEY", ""),
		Secret:    env.String("MIXPANEL_SECRET", ""),
		ProjectID: env.String("MIXPANEL_PROJECT_ID", ""),
	}
	for _, c := range m.configure {
		c(&cfg)
	}
	m.config = cfg
	app.Services(m)
	return nil
}

// From resolves the registered service.
func From(ctx context.Context) *Mixpanel { return laravel.ServicesOf[*Mixpanel](ctx) }

func (m *Mixpanel) token() (string, error) {
	if m.config.Token == "" {
		return "", &MissingError{What: "token"}
	}
	return m.config.Token, nil
}

func (m *Mixpanel) query() (*httpclient.Client, error) {
	if m.config.APIKey == "" || m.config.Secret == "" {
		return nil, &MissingError{What: "API key and secret"}
	}
	return httpclient.AcceptJSON().BasicAuth(m.config.APIKey, m.config.Secret), nil
}

func text(res *httpclient.Response, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if res.Failed() {
		return "", &APIError{Status: res.Status, Body: string(res.Body)}
	}
	return string(res.Body), nil
}

func decode(res *httpclient.Response, err error) (Result, error) {
	body, err := text(res, err)
	if err != nil {
		return nil, err
	}
	var result Result
	_ = json.Unmarshal([]byte(body), &result) // ponytail: non-JSON body = nil result, like the PHP package
	return result, nil
}

func day(t time.Time) string { return t.Format(time.DateOnly) }

// TrackEvent tracks one event; properties may be nil.
func (m *Mixpanel) TrackEvent(ctx context.Context, event, distinctID string, properties map[string]any) (Result, error) {
	token, err := m.token()
	if err != nil {
		return nil, err
	}
	props := map[string]any{}
	for k, v := range properties {
		props[k] = v
	}
	props["token"] = token
	props["distinct_id"] = distinctID
	return decode(httpclient.JSON([]any{map[string]any{"event": event, "properties": props}}).Post(ctx, ingestionURL+"/track"))
}

// SetProfile $sets properties on a user profile.
func (m *Mixpanel) SetProfile(ctx context.Context, distinctID string, properties map[string]any) (Result, error) {
	token, err := m.token()
	if err != nil {
		return nil, err
	}
	return decode(httpclient.JSON([]any{map[string]any{"$token": token, "$distinct_id": distinctID, "$set": properties}}).
		Post(ctx, ingestionURL+"/engage"))
}

// QueryEvents returns insights for one event ("all" for every event). Zero dates = the last 30
// days.
func (m *Mixpanel) QueryEvents(ctx context.Context, event string, from, to time.Time) (Result, error) {
	client, err := m.query()
	if err != nil {
		return nil, err
	}
	if m.config.ProjectID == "" {
		return nil, &MissingError{What: "project ID"}
	}
	if to.IsZero() {
		to = time.Now()
	}
	if from.IsZero() {
		from = to.AddDate(0, 0, -30)
	}
	return decode(client.JSON(map[string]any{
		"project_id": m.config.ProjectID,
		"events":     []map[string]string{{"event": event}},
		"time_range": map[string]string{"from_date": day(from), "to_date": day(to)},
	}).Post(ctx, queryURL+"/insights"))
}

// Funnel returns a funnel's data; zero dates are left out.
func (m *Mixpanel) Funnel(ctx context.Context, funnelID string, from, to time.Time) (Result, error) {
	client, err := m.query()
	if err != nil {
		return nil, err
	}
	query := url.Values{"funnel_id": {funnelID}}
	if !from.IsZero() {
		query.Set("from_date", day(from))
	}
	if !to.IsZero() {
		query.Set("to_date", day(to))
	}
	return decode(client.Query(query).Get(ctx, queryURL+"/funnels"))
}

// Retention returns birth retention, optionally from a bornEvent ("" = any).
func (m *Mixpanel) Retention(ctx context.Context, from, to time.Time, bornEvent string) (Result, error) {
	client, err := m.query()
	if err != nil {
		return nil, err
	}
	query := url.Values{"from_date": {day(from)}, "to_date": {day(to)}, "retention_type": {"birth"}}
	if bornEvent != "" {
		query.Set("born_event", bornEvent)
	}
	return decode(client.Query(query).Get(ctx, queryURL+"/retention"))
}

// ExportEvents returns raw events as newline-delimited JSON, optionally of one event ("" = all).
func (m *Mixpanel) ExportEvents(ctx context.Context, from, to time.Time, event string) (string, error) {
	client, err := m.query()
	if err != nil {
		return "", err
	}
	query := url.Values{"from_date": {day(from)}, "to_date": {day(to)}}
	if event != "" {
		list, _ := json.Marshal([]string{event})
		query.Set("event", string(list))
	}
	return text(client.Query(query).Get(ctx, exportURL+"/export"))
}
