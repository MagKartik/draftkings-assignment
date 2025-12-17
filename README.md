# DraftKings NFL Odds Scraper

A high-performance Go application that fetches and monitors NFL betting odds from DraftKings Sportsbook in real-time.

## Features

- **Real-time monitoring** — 10-second polling with accurate ticker-based intervals
- **Graceful shutdown** — Handles SIGINT/SIGTERM for clean termination
- **Connection pooling** — Reusable HTTP client with keep-alive connections
- **Streaming JSON** — Memory-efficient decode/encode without buffering
- **Zero dependencies** — Uses only Go standard library
- **Context-aware** — Cancellable requests with 30s timeout

## Quick Start

```bash
go run main.go
```

Build and run:

```bash
go build -o scraper && ./scraper
```

Stop with `Ctrl+C` for graceful shutdown.

## Output

Each market is output as a JSON line to stdout:

```json
{"timestamp":"2025-12-18T14:30:45Z","gameDescription":"Kansas City Chiefs @ Buffalo Bills","side":"Kansas City Chiefs","odds":1.91,"number":-3.5,"betType":"Spread"}
```

Errors:

```json
{"timestamp":"2025-12-18T14:30:45Z","error":"fetch API: connection timeout"}
```


### Components

| Component | Purpose |
|-----------|---------|
| `Scraper` | Encapsulates HTTP client and JSON encoder |
| `parseMarkets()` | Transforms API response with O(1) lookups |
| `validBetTypes` | Map-based filter for Moneyline/Spread |

## Data Model

```go
type Market struct {
    Timestamp       time.Time `json:"timestamp"`
    GameDescription string    `json:"gameDescription"`
    Side            string    `json:"side"`
    Odds            float64   `json:"odds"`
    Number          float64   `json:"number"`
    BetType         string    `json:"betType"`
}
```

## Configuration

Constants in `main.go`:

```go
const (
    apiURL       = "..."              // DraftKings API endpoint
    pollInterval = 10 * time.Second   // Polling frequency
    httpTimeout  = 30 * time.Second   // Request timeout
)
```

## Optimizations

| Technique | Benefit |
|-----------|---------|
| `http.Transport` with pooling | Reuses TCP connections |
| `json.NewDecoder` streaming | No intermediate buffer allocation |
| Pre-allocated maps with capacity | Reduces map growth overhead |
| Pointer storage in lookup maps | Avoids struct copying |
| Map-based bet type validation | O(1) vs O(n) string comparisons |
| `time.Ticker` vs `time.Sleep` | Accurate intervals, accounts for processing time |

## Why API Over HTML Scraping?

| Aspect | API | HTML |
|--------|-----|------|
| **Data size** | ~KB JSON | ~MB page + JS |
| **Parsing** | Native JSON decode | DOM + regex |
| **Stability** | Versioned endpoints | Breaks on CSS changes |
| **Resources** | Lightweight HTTP | Headless browser |

## Discovery Approach

When approaching this project, I started by inspecting the DraftKings Sportsbook website using browser developer tools (Network tab). Through this investigation, I discovered that the odds data is fetched from a REST API endpoint rather than being rendered directly in the HTML.

**Key API Endpoint:**

```
https://sportsbook-nash.draftkings.com/sites/US-VA-SB/api/sportscontent/controldata/league/leagueSubcategory/v1/markets
```

This approach of analyzing network traffic to identify underlying APIs is more robust than HTML scraping—the API provides structured JSON with well-defined schemas, while frontend markup changes frequently with design updates.

## API Response Structure

The DraftKings API returns three collections joined by ID:

1. **Events** — Game info (teams, matchup name)
2. **Markets** — Bet types (Moneyline, Spread)
3. **Selections** — Individual odds with points

---

*Built by analyzing DraftKings network traffic to identify the underlying REST API.*
