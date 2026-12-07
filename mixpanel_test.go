package mixpanel_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	mixpanel "github.com/jeffersongoncalves/laravel-go-mixpanel-api"
)

var env = map[string]string{
	"MIXPANEL_TOKEN":      "tok",
	"MIXPANEL_API_KEY":    "user",
	"MIXPANEL_SECRET":     "pass",
	"MIXPANEL_PROJECT_ID": "42",
}

func newApp(t *testing.T) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{mixpanel.New()}}, laraveltest.Env(env))
	return client, httpclienttest.New(client)
}

func day(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

func TestIngestionAndQueries(t *testing.T) {
	client, fake := newApp(t)
	fake.Respond("data.mixpanel.com/*", httpclienttest.Text("{\"event\":\"a\"}\n{\"event\":\"b\"}\n"))
	fake.Respond("*", httpclienttest.JSON(map[string]any{"status": 1}))
	ctx := client.Context()
	mp := mixpanel.From(ctx)
	if _, err := mp.TrackEvent(ctx, "signup", "u1", map[string]any{"plan": "pro"}); err != nil {
		t.Fatal(err)
	}
	if _, err := mp.QueryEvents(ctx, "all", day(1), day(30)); err != nil {
		t.Fatal(err)
	}
	if _, err := mp.Retention(ctx, day(1), day(30), ""); err != nil {
		t.Fatal(err)
	}
	export, err := mp.ExportEvents(ctx, day(1), day(2), "signup")
	if err != nil || len(strings.Split(strings.TrimSpace(export), "\n")) != 2 {
		t.Fatalf("export = %q, %v", export, err)
	}

	sent := fake.Sent()
	var track []struct{ Properties map[string]any }
	if sent[0].URL != "https://api.mixpanel.com/track" || json.Unmarshal(sent[0].Body, &track) != nil ||
		track[0].Properties["token"] != "tok" || track[0].Properties["distinct_id"] != "u1" || track[0].Properties["plan"] != "pro" ||
		sent[0].Header.Get("Authorization") != "" {
		t.Errorf("track = %s %s %v", sent[0].URL, sent[0].Body, sent[0].Header)
	}
	var insights struct {
		ProjectID string `json:"project_id"`
		TimeRange struct {
			FromDate string `json:"from_date"`
		} `json:"time_range"`
	}
	if sent[1].Header.Get("Authorization") != "Basic dXNlcjpwYXNz" || json.Unmarshal(sent[1].Body, &insights) != nil ||
		insights.ProjectID != "42" || insights.TimeRange.FromDate != "2026-11-01" {
		t.Errorf("insights = %s %v", sent[1].Body, sent[1].Header)
	}
	if !strings.Contains(sent[2].URL, "retention_type=birth") || strings.Contains(sent[2].URL, "born_event") {
		t.Errorf("retention = %s", sent[2].URL)
	}
	if !strings.Contains(sent[3].URL, "event=%5B%22signup%22%5D") {
		t.Errorf("export = %s", sent[3].URL)
	}
}

func TestErrors(t *testing.T) {
	client, fake := newApp(t)
	fake.Respond("*", httpclienttest.Text("nope").WithStatus(401))
	ctx := client.Context()
	var api *mixpanel.APIError
	if _, err := mixpanel.From(ctx).Funnel(ctx, "7", time.Time{}, time.Time{}); !errors.As(err, &api) || api.Status != 401 || api.Body != "nope" {
		t.Errorf("funnel = %v", err)
	}
	none := mixpanel.WithConfig(mixpanel.Config{})
	var missing *mixpanel.MissingError
	if _, err := none.TrackEvent(ctx, "x", "u", nil); !errors.As(err, &missing) || missing.What != "token" {
		t.Errorf("no token = %v", err)
	}
	if _, err := none.Funnel(ctx, "7", time.Time{}, time.Time{}); !errors.As(err, &missing) {
		t.Errorf("no key = %v", err)
	}
	noProject := mixpanel.WithConfig(mixpanel.Config{Token: "tok", APIKey: "user", Secret: "pass"})
	if _, err := noProject.QueryEvents(ctx, "all", time.Time{}, time.Time{}); !errors.As(err, &missing) || missing.What != "project ID" {
		t.Errorf("no project = %v", err)
	}
}
