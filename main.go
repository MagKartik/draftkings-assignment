package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

const (
	apiURL       = "https://sportsbook-nash.draftkings.com/sites/US-VA-SB/api/sportscontent/controldata/league/leagueSubcategory/v1/markets?isBatchable=false&templateVars=88808%2C4518&eventsQuery=%24filter%3DleagueId%20eq%20%2788808%27%20AND%20clientMetadata%2FSubcategories%2Fany%28s%3A%20s%2FId%20eq%20%274518%27%29&marketsQuery=%24filter%3DclientMetadata%2FsubCategoryId%20eq%20%274518%27%20AND%20tags%2Fall%28t%3A%20t%20ne%20%27SportcastBetBuilder%27%29&include=Events&entity=events"
	pollInterval = 10 * time.Second
	httpTimeout  = 30 * time.Second
)

// Bet types
const (
	BetTypeMoneyline = "Moneyline"
	BetTypeSpread    = "Spread"
)

// validBetTypes for O(1) lookup
var validBetTypes = map[string]struct{}{
	BetTypeMoneyline: {},
	BetTypeSpread:    {},
}

// Market represents a parsed betting market
type Market struct {
	Timestamp       time.Time `json:"timestamp"`
	GameDescription string    `json:"gameDescription"`
	Side            string    `json:"side"`
	Odds            float64   `json:"odds"`
	Number          float64   `json:"number"`
	BetType         string    `json:"betType"`
}

// API Response structures
type (
	APIResponse struct {
		Events     []Event     `json:"events"`
		Markets    []APIMarket `json:"markets"`
		Selections []Selection `json:"selections"`
	}

	Event struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

	APIMarket struct {
		ID         string     `json:"id"`
		EventID    string     `json:"eventId"`
		Name       string     `json:"name"`
		MarketType MarketType `json:"marketType"`
	}

	MarketType struct {
		Name string `json:"name"`
	}

	Selection struct {
		MarketID    string      `json:"marketId"`
		Label       string      `json:"label"`
		DisplayOdds DisplayOdds `json:"displayOdds"`
		TrueOdds    float64     `json:"trueOdds"`
		Points      float64     `json:"points"`
	}

	DisplayOdds struct {
		Decimal string `json:"decimal"`
	}
)

// Scraper handles fetching and parsing odds
type Scraper struct {
	client  *http.Client
	encoder *json.Encoder
}

// NewScraper creates a new Scraper with configured HTTP client
func NewScraper() *Scraper {
	return &Scraper{
		client: &http.Client{
			Timeout: httpTimeout,
			Transport: &http.Transport{
				MaxIdleConns:        10,
				IdleConnTimeout:     90 * time.Second,
				DisableCompression:  false,
				MaxIdleConnsPerHost: 5,
			},
		},
		encoder: json.NewEncoder(os.Stdout),
	}
}

func main() {
	log.Printf("Starting DraftKings Odds Scraper (poll interval: %v)", pollInterval)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Graceful shutdown on SIGINT/SIGTERM
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("Shutting down...")
		cancel()
	}()

	scraper := NewScraper()
	scraper.run(ctx)
}

func (s *Scraper) run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	// Fetch immediately on start
	s.fetchAndLog(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.fetchAndLog(ctx)
		}
	}
}

func (s *Scraper) fetchAndLog(ctx context.Context) {
	markets, err := s.fetchOdds(ctx)
	now := time.Now()

	if err != nil {
		s.encoder.Encode(map[string]any{
			"timestamp": now.Format(time.RFC3339),
			"error":     err.Error(),
		})
		return
	}

	for i := range markets {
		markets[i].Timestamp = now
		s.encoder.Encode(&markets[i])
	}
}

func (s *Scraper) fetchOdds(ctx context.Context) ([]Market, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API status: %d", resp.StatusCode)
	}

	var apiResp APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode JSON: %w", err)
	}

	return parseMarkets(&apiResp), nil
}

func parseMarkets(resp *APIResponse) []Market {
	// Build lookup maps with pre-allocated capacity
	eventMap := make(map[string]string, len(resp.Events))
	for _, e := range resp.Events {
		eventMap[e.ID] = e.Name
	}

	marketMap := make(map[string]*APIMarket, len(resp.Markets))
	for i := range resp.Markets {
		marketMap[resp.Markets[i].ID] = &resp.Markets[i]
	}

	// Pre-allocate result slice (estimate ~2 selections per market)
	markets := make([]Market, 0, len(resp.Selections))

	for _, sel := range resp.Selections {
		mkt, ok := marketMap[sel.MarketID]
		if !ok {
			continue
		}

		eventName, ok := eventMap[mkt.EventID]
		if !ok {
			continue
		}

		betType := mkt.MarketType.Name
		if betType == "" {
			betType = mkt.Name
		}

		if _, valid := validBetTypes[betType]; !valid {
			continue
		}

		markets = append(markets, Market{
			GameDescription: eventName,
			Side:            sel.Label,
			Odds:            parseOdds(sel),
			Number:          sel.Points,
			BetType:         betType,
		})
	}

	return markets
}

func parseOdds(sel Selection) float64 {
	if sel.DisplayOdds.Decimal != "" {
		if odds, err := strconv.ParseFloat(sel.DisplayOdds.Decimal, 64); err == nil {
			return odds
		}
	}
	return sel.TrueOdds
}
