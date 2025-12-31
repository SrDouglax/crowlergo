package crawler

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"golang.org/x/net/html"
)

func NewSpider(maxDepth int, maxResults int, concurrency int, includeSubpages bool, initialVisited []string) *Spider {
	visited := make(map[string]bool)
	for _, v := range initialVisited {
		visited[v] = true
	}

	dialSem := make(chan struct{}, 32)

	dnsCache := make(map[string]string)
	var dnsMu sync.RWMutex

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Resolver: &net.Resolver{
			PreferGo: true,
		},
	}

	transport := &http.Transport{
		MaxIdleConns:        concurrency,
		MaxIdleConnsPerHost: concurrency,
		IdleConnTimeout:     90 * time.Second,
		DisableKeepAlives:   false,
		TLSNextProto:        make(map[string]func(authority string, c *tls.Conn) http.RoundTripper),
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}

			dnsMu.RLock()
			ip, ok := dnsCache[host]
			dnsMu.RUnlock()

			if ok {

				return dialer.DialContext(ctx, network, net.JoinHostPort(ip, port))
			}

			select {
			case dialSem <- struct{}{}:
			case <-ctx.Done():
				return nil, ctx.Err()
			}

			ips, err := dialer.Resolver.LookupHost(ctx, host)

			<-dialSem

			if err != nil {
				return nil, err
			}

			if len(ips) == 0 {
				return nil, fmt.Errorf("no IPs found for %s", host)
			}

			ip = ips[0]

			dnsMu.Lock()
			dnsCache[host] = ip
			dnsMu.Unlock()

			return dialer.DialContext(ctx, network, net.JoinHostPort(ip, port))
		},
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   60 * time.Second,
	}

	return &Spider{
		visited:         visited,
		config:          Config{MaxDepth: maxDepth, MaxResults: maxResults, Concurrency: concurrency, RequestDelay: 1 * time.Second, IncludeSubpages: includeSubpages},
		semaphore:       make(chan struct{}, concurrency),
		lastRequestTime: make(map[string]time.Time),
		client:          client,
	}
}

func (s *Spider) Crawl(startURL string, eventChan chan<- Event) (Stats, error) {
	parsedURL, err := url.Parse(startURL)
	if err != nil {
		return Stats{}, err
	}

	defer close(eventChan)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	workerChan := make(chan crawlJob, s.config.Concurrency)
	resultChan := make(chan crawlResult, s.config.Concurrency)

	var wg sync.WaitGroup
	for i := 0; i < s.config.Concurrency; i++ {
		wg.Add(1)
		go s.worker(ctx, workerChan, resultChan, eventChan, &wg)
	}

	queue := []crawlJob{
		{URL: startURL, SourceURL: "", Depth: 0, Host: parsedURL.Host},
	}

	s.mu.Lock()
	s.visited[startURL] = true
	s.mu.Unlock()

	var stats Stats
	var collectedCount int
	activeWorkers := 0

	mergeStats := func(dst *Stats, src Stats) {
		dst.TotalRequests += src.TotalRequests
		dst.Success += src.Success
		dst.Failed += src.Failed
		dst.Canceled += src.Canceled
		if dst.DepthCounts == nil {
			dst.DepthCounts = make(map[int]int)
		}
		for d, count := range src.DepthCounts {
			dst.DepthCounts[d] += count
		}
	}

loop:
	for {

		if len(queue) == 0 && activeWorkers == 0 {
			break loop
		}

		var jobChan chan<- crawlJob
		var nextJob crawlJob

		if len(queue) > 0 {
			nextJob = queue[0]
			jobChan = workerChan
		}

		select {
		case jobChan <- nextJob:

			queue = queue[1:]
			activeWorkers++

		case res := <-resultChan:
			activeWorkers--

			mergeStats(&stats, res.Stats)

			if stats.Success >= s.config.MaxResults {
				cancel()
				break loop
			}

			if res.Error != nil {
				if ctx.Err() == nil {
					if res.Job.Retries < 3 {

						newJob := res.Job
						newJob.Retries++
						queue = append(queue, newJob)

					} else {

						eventChan <- Event{Type: EventError, URL: res.Job.URL, Msg: res.Error.Error()}
					}
				}
				continue
			}

			if res.Stats.Success > 0 {
				eventChan <- Event{Type: EventProgress, Count: stats.Success, Stats: stats, Result: Result{URL: res.Job.URL, SourceURL: res.Job.SourceURL}}
			}

			for _, link := range res.Links {

				var itemToAdd string
				if s.config.IncludeSubpages {
					itemToAdd = link
				} else {
					if u, err := url.Parse(link); err == nil && u.Host != "" {
						itemToAdd = u.Host
					}
				}

				s.mu.Lock()
				alreadyVisited := s.visited[itemToAdd]
				if !alreadyVisited {
					s.visited[itemToAdd] = true
					collectedCount++

					if u, err := url.Parse(link); err == nil {
						queue = append(queue, crawlJob{
							URL:       link,
							SourceURL: res.Job.URL,
							Depth:     res.Job.Depth + 1,
							Host:      u.Host,
						})
					}
				}
				s.mu.Unlock()
			}

		case <-ctx.Done():
			break loop
		}
	}

	close(workerChan)
	wg.Wait()
	close(resultChan)

	return stats, nil
}

func (s *Spider) worker(ctx context.Context, jobChan <-chan crawlJob, resultChan chan<- crawlResult, eventChan chan<- Event, wg *sync.WaitGroup) {
	defer wg.Done()

	for job := range jobChan {
		select {
		case <-ctx.Done():
			return
		default:
		}

		time.Sleep(100 * time.Millisecond)

		var res crawlResult
		res.Job = job
		res.Stats.DepthCounts = map[int]int{job.Depth: 1}
		res.Stats.TotalRequests = 1

		if job.Depth > s.config.MaxDepth || IsIgnoredExtension(job.URL) {
			resultChan <- res
			continue
		}

		s.waitDomain(ctx, job.Host)

		eventChan <- Event{Type: EventStart, URL: job.URL}

		req, err := http.NewRequestWithContext(ctx, "GET", job.URL, nil)
		if err != nil {
			eventChan <- Event{Type: EventEnd, URL: job.URL}
			if ctx.Err() != nil {
				res.Stats.Canceled = 1
			} else {
				res.Stats.Failed = 1
				res.Error = fmt.Errorf("Error: %v", err)
			}
			resultChan <- res
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

		resp, err := s.client.Do(req)
		if err != nil {
			eventChan <- Event{Type: EventEnd, URL: job.URL}
			if ctx.Err() != nil {
				res.Stats.Canceled = 1
			} else {
				res.Stats.Failed = 1
				res.Error = fmt.Errorf("Error fetching: %v", err)
			}
			resultChan <- res
			continue
		}

		if resp.StatusCode != 200 {
			resp.Body.Close()
			eventChan <- Event{Type: EventEnd, URL: job.URL}
			res.Stats.Failed = 1
			res.Error = fmt.Errorf("Status Code %d", resp.StatusCode)
			resultChan <- res
			continue
		}

		res.Stats.Success = 1

		tokenizer := html.NewTokenizer(resp.Body)
		for {
			tokenType := tokenizer.Next()
			if tokenType == html.ErrorToken {
				break
			}

			if tokenType == html.StartTagToken {
				token := tokenizer.Token()
				if token.Data == "a" {
					for _, attr := range token.Attr {
						if attr.Key == "href" {
							link := CleanURL(attr.Val, job.URL)
							if link != "" {
								res.Links = append(res.Links, link)
							}
						}
					}
				}
			}
		}
		resp.Body.Close()

		eventChan <- Event{Type: EventEnd, URL: job.URL}

		select {
		case <-ctx.Done():
			return
		case resultChan <- res:
		}
	}
}

func (s *Spider) waitDomain(ctx context.Context, host string) {
	host = cleanHost(host)

	s.lastRequestMu.Lock()
	lastTime, ok := s.lastRequestTime[host]
	now := time.Now()

	if ok {
		nextAllowed := lastTime.Add(s.config.RequestDelay)
		if now.Before(nextAllowed) {
			sleepDuration := nextAllowed.Sub(now)
			s.lastRequestTime[host] = nextAllowed
			s.lastRequestMu.Unlock()

			select {
			case <-ctx.Done():
			case <-time.After(sleepDuration):
			}
			return
		}
	}
	s.lastRequestTime[host] = now
	s.lastRequestMu.Unlock()
}
