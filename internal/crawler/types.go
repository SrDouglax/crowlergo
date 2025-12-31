package crawler

import (
	"net/http"
	"sync"
	"time"
)

type Result struct {
	URL       string
	SourceURL string
}

type EventType int

const (
	EventStart EventType = iota
	EventEnd
	EventProgress
	EventError
)

type Event struct {
	Type   EventType
	URL    string
	Msg    string
	Count  int
	Stats  Stats
	Result Result
}

type Stats struct {
	TotalRequests int
	Success       int
	Failed        int
	Canceled      int
	DepthCounts   map[int]int
}

type Config struct {
	MaxDepth        int
	MaxResults      int
	Concurrency     int
	RequestDelay    time.Duration
	IncludeSubpages bool
}

type Spider struct {
	visited         map[string]bool
	mu              sync.RWMutex
	config          Config
	semaphore       chan struct{}
	lastRequestTime map[string]time.Time
	lastRequestMu   sync.Mutex
	client          *http.Client
}

type crawlJob struct {
	URL       string
	SourceURL string
	Depth     int
	Host      string
	Retries   int
}

type crawlResult struct {
	Job   crawlJob
	Links []string
	Stats Stats
	Error error
}
