![Laravel Go Mixpanel API](banners/laravel-go-mixpanel-api.png)

# Laravel Go Mixpanel API

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-mixpanel-api?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-mixpanel-api/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-mixpanel-api/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-mixpanel-api/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-mixpanel-api?style=flat-square)](LICENSE.md)

Mixpanel API client for [Laravel for Go](https://go.laravel.com): ingestion (track events, set profiles) and the query APIs (insights, funnels, retention, raw export).

Go port of [jeffersongoncalves/laravel-mixpanel-api](https://github.com/jeffersongoncalves/laravel-mixpanel-api). Where the PHP package returns `null` on failure, every method here returns an `error`: an error status is a `*mixpanel.APIError` with the raw body, and a call whose credential is not configured is a `*mixpanel.MissingError`.

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-mixpanel-api
```

```go
import mixpanel "github.com/jeffersongoncalves/laravel-go-mixpanel-api"

laravel.Options{
	Packages: []laravel.Package{mixpanel.New()},
}
```

## Configuration

| Env | Meaning |
|---|---|
| `MIXPANEL_TOKEN` | Project token, for ingestion |
| `MIXPANEL_API_KEY` | Service account user or API key, for queries |
| `MIXPANEL_SECRET` | Service account secret, for queries |
| `MIXPANEL_PROJECT_ID` | Needed by insights |

## Usage

```go
mp := mixpanel.From(r)

mp.TrackEvent(r, "signup", userID, map[string]any{"plan": "pro"})
mp.SetProfile(r, userID, map[string]any{"$email": email})

insights, err := mp.QueryEvents(r, "all", time.Time{}, time.Time{}) // zero dates = the last 30 days
funnel, err := mp.Funnel(r, "7", from, to)                         // zero dates are left out
retention, err := mp.Retention(r, from, to, "")                    // birth retention; "" = any born event
ndjson, err := mp.ExportEvents(r, from, to, "signup")              // raw newline-delimited JSON
```

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
