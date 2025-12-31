package main

import (
	"crowlergo/internal/crawler"
	"crowlergo/internal/output"
	"crowlergo/internal/ui"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

func init() {
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
	}
}

func main() {

	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s <url> [options]\n", os.Args[0])
		fmt.Println("\nOptions:")
		flag.PrintDefaults()
	}

	outputFile := flag.String("output", "results.csv", "Output file path (e.g. results.txt)")
	format := flag.String("format", "csv", "File format: txt or csv")
	input := flag.String("input", "", "File containing already visited URLs (txt or csv)")
	maxDepth := flag.Int("depth", 5, "Maximum crawling depth")
	maxResults := flag.Int("limit", 1000, "Maximum number of results to collect")
	concurrency := flag.Int("concurrency", 100, "Number of concurrent workers")
	includeSubpages := flag.Bool("subpages", false, "Include subpages (full URLs) in results")
	newOnly := flag.Bool("new-only", false, "Save only newly discovered URLs (don't merge with input file)")
	noPath := flag.Bool("no-path", false, "Disable discovery path tracking and reconstruction")

	var args []string
	var startURL string

	for i := 1; i < len(os.Args); i++ {
		arg := os.Args[i]
		if !strings.HasPrefix(arg, "-") && startURL == "" {
			startURL = arg
		} else {
			args = append(args, arg)
		}
	}

	os.Args = append([]string{os.Args[0]}, args...)
	flag.Parse()

	if startURL == "" {
		if flag.NArg() > 0 {
			startURL = flag.Arg(0)
		} else {
			fmt.Println("Error: Initial URL not provided.")
			flag.Usage()
			os.Exit(1)
		}
	}

	outputFlagTouched := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "output" {
			outputFlagTouched = true
		}
	})

	if !outputFlagTouched && *format == "txt" {
		*outputFile = "results.txt"
	}

	var visited []string
	if *input != "" {
		var err error
		visited, err = output.ReadVisited(*input)
		if err != nil {
			fmt.Printf("Error reading input file: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Loaded %d visited URLs.\n", len(visited))
	}

	finalFormat := *format
	if finalFormat == "txt" && strings.HasSuffix(strings.ToLower(*outputFile), ".csv") {
		finalFormat = "csv"
	}

	var header []string
	if finalFormat == "csv" && !*noPath {
		header = []string{"URL", "Discovery Path"}
	} else if finalFormat == "csv" {
		header = []string{"URL"}
	}

	writer, err := output.NewResultsWriter(*outputFile, finalFormat, header)
	if err != nil {
		fmt.Printf("Error capturing output file: %v\n", err)
		os.Exit(1)
	}
	defer writer.Close()

	if !*newOnly && len(visited) > 0 {
		for _, v := range visited {
			if finalFormat == "csv" {
				if !*noPath {
					writer.WriteResult([]string{v, "[already visited]"})
				} else {
					writer.WriteResult([]string{v})
				}
			} else {

				writer.WriteResult([]string{v})
			}
		}
	}

	fmt.Printf("Starting spider on %s...\n", startURL)
	spider := crawler.NewSpider(*maxDepth, *maxResults, *concurrency, *includeSubpages, visited)

	getPath := func(target string, provenance map[string]string) string {
		var path []string
		curr := target
		seen := make(map[string]bool)
		for curr != "" {
			if seen[curr] {
				break
			}
			seen[curr] = true
			path = append([]string{curr}, path...)

			lookupKey := curr
			if !*includeSubpages {
				if u, err := url.Parse(curr); err == nil && u.Host != "" {
					lookupKey = u.Host
				}
			}
			curr = provenance[lookupKey]
		}

		if len(path) == 0 {
			return ""
		}

		var compressed []string
		var currentHost string
		var currentPaths []string

		for _, uStr := range path {
			u, err := url.Parse(uStr)
			var host, pathStr string

			if err != nil || u.Host == "" {

				host = uStr
				pathStr = "/"
			} else {
				host = u.Host
				pathStr = u.Path
				if pathStr == "" {
					pathStr = "/"
				}
			}

			cleanH := strings.TrimPrefix(host, "www.")
			cleanCurr := strings.TrimPrefix(currentHost, "www.")

			if cleanH == cleanCurr {

				exists := false
				for _, p := range currentPaths {
					if p == pathStr {
						exists = true
						break
					}
				}
				if !exists {
					currentPaths = append(currentPaths, pathStr)
				}
			} else {
				if currentHost != "" {

					if len(currentPaths) == 1 && currentPaths[0] == "/" {
						compressed = append(compressed, currentHost)
					} else {
						compressed = append(compressed, fmt.Sprintf("%s (%s)", currentHost, strings.Join(currentPaths, " > ")))
					}
				}
				currentHost = host
				currentPaths = []string{pathStr}
			}
		}
		if currentHost != "" {
			if len(currentPaths) == 1 && currentPaths[0] == "/" {
				compressed = append(compressed, currentHost)
			} else {
				compressed = append(compressed, fmt.Sprintf("%s (%s)", currentHost, strings.Join(currentPaths, " > ")))
			}
		}

		return strings.Join(compressed, " > ")
	}

	eventChan := make(chan crawler.Event, *concurrency*10)
	console := ui.NewConsole()

	var collectedCount int
	var stats crawler.Stats
	done := make(chan struct{})

	provenance := make(map[string]string)
	startTime := time.Now()

	go func() {

		tempEventChan := make(chan crawler.Event)
		go func() {
			for event := range tempEventChan {
				if event.Type == crawler.EventProgress && event.Result.URL != "" {
					child := event.Result.URL
					parent := event.Result.SourceURL

					if !*noPath {
						lookupChild := child
						if !*includeSubpages {
							if u, err := url.Parse(child); err == nil && u.Host != "" {
								lookupChild = u.Host
							}
						}
						provenance[lookupChild] = parent
					}

					displayURL := child
					if !*includeSubpages {
						if u, err := url.Parse(child); err == nil && u.Host != "" {
							displayURL = u.Host
						}
					}

					if !*noPath {
						path := getPath(child, provenance)
						writer.WriteResult([]string{displayURL, path})
					} else {
						writer.WriteResult([]string{displayURL})
					}

					collectedCount++
				}
				eventChan <- event
			}
			close(eventChan)
		}()
		stats, err = spider.Crawl(startURL, tempEventChan)
		close(done)
	}()

	console.Start(eventChan, *maxResults)
	<-done

	if err != nil {
		fmt.Printf("Error during crawling: %v\n", err)
		return
	}

	duration := time.Since(startTime).Round(time.Second)

	fmt.Println("\n=========== CRAWLING SUMMARY ===========")
	fmt.Printf("Status:       Done\n")
	fmt.Printf("Duration:     %s\n", duration)
	fmt.Printf("Total Reqs:   %d\n", stats.TotalRequests)
	fmt.Printf("Success:      %d\n", stats.Success)
	fmt.Printf("Failed:       %d\n", stats.Failed)
	fmt.Printf("Canceled:     %d\n", stats.Canceled)
	fmt.Printf("Collected:    %d\n", collectedCount)

	fmt.Println("--- Depth Distribution ---")
	maxDepthReached := 0
	for d := range stats.DepthCounts {
		if d > maxDepthReached {
			maxDepthReached = d
		}
	}
	for i := 0; i <= maxDepthReached; i++ {
		count := stats.DepthCounts[i]
		if count > 0 {
			fmt.Printf("Depth %d:      %d\n", i, count)
		}
	}
	fmt.Println("========================================")
	fmt.Printf("Results saved to %s\n", *outputFile)
}
