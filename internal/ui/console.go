package ui

import (
	"crowlergo/internal/crawler"
	"fmt"
	"strings"
	"time"
)

type Console struct {
	activeRequests   map[string]bool
	collectedCount   int
	stats            crawler.Stats
	lastLinesPrinted int
	startTime        time.Time
}

func NewConsole() *Console {
	return &Console{
		activeRequests: make(map[string]bool),
		startTime:      time.Now(),
	}
}

func (c *Console) Start(eventChan <-chan crawler.Event, maxResults int) {
	fmt.Println()

	for event := range eventChan {
		switch event.Type {
		case crawler.EventStart:
			c.activeRequests[event.URL] = true
		case crawler.EventEnd, crawler.EventError:
			delete(c.activeRequests, event.URL)
		case crawler.EventProgress:
			c.collectedCount = event.Count
			c.stats = event.Stats
		}

		c.render(maxResults)
	}

	c.clear()
}

func (c *Console) render(maxResults int) {
	if c.lastLinesPrinted > 0 {
		fmt.Printf("\033[%dA", c.lastLinesPrinted)
		fmt.Print("\033[J")
	}

	lines := 0
	percentage := float64(c.collectedCount) / float64(maxResults) * 100
	if percentage > 100 {
		percentage = 100
	}
	filled := int(percentage / 5)
	bar := strings.Repeat("█", filled) + strings.Repeat("░", 20-filled)

	fmt.Printf("Progress: [%s] %d/%d (Time: %s)\n", bar, c.collectedCount, maxResults, time.Since(c.startTime).Round(time.Second))
	lines++

	// Stats rendering
	maxDepth := 0
	for d := range c.stats.DepthCounts {
		if d > maxDepth {
			maxDepth = d
		}
	}
	fmt.Printf("Reqs: %d | Success: %d | Failed: %d | Canceled: %d | Max Depth: %d\n", c.stats.TotalRequests, c.stats.Success, c.stats.Failed, c.stats.Canceled, maxDepth)
	lines++

	fmt.Println("Active Requests:")
	lines++

	count := 0
	for url := range c.activeRequests {
		if count >= 10 {
			fmt.Printf("... and %d more ...\n", len(c.activeRequests)-10)
			lines++
			break
		}
		displayURL := url
		if len(displayURL) > 80 {
			displayURL = displayURL[:77] + "..."
		}
		fmt.Printf(" -> %s\n", displayURL)
		lines++
		count++
	}

	c.lastLinesPrinted = lines
}

func (c *Console) clear() {
	if c.lastLinesPrinted > 0 {
		fmt.Printf("\033[%dA", c.lastLinesPrinted)
		fmt.Print("\033[J")
	}
}
