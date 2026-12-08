// Command load_baseline measures HTTP latency and throughput of the running
// KruHub API to record a reproducible performance baseline (AF-07, issue #177).
//
// Stdlib only — no external load tooling, no new infrastructure.
//
// Usage:
//
//	go run scripts/load_baseline.go -target http://localhost:8090 -n 500 -c 10
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type request struct {
	method string
	path   string
	body   string
	note   string
	token  string
}

// defaultRequests exercises the HTTP/middleware layer and error paths without
// mutating data or triggering auth rate limits. The authenticated /me request
// is opt-in through LOAD_TEST_BEARER_TOKEN.
var defaultRequests = []request{
	{method: http.MethodGet, path: "/healthz", note: "health check (no DB)"},
	{method: http.MethodGet, path: "/api/v1/nonexistent", note: "JSON 404 error envelope"},
	{method: http.MethodGet, path: "/uploads/__baseline__missing.jpg", note: "static file 404"},
	{method: http.MethodPost, path: "/api/v1/auth/login", body: `{"email":"baseline@example.invalid","password":"x"}`, note: "auth login (DB + bcrypt), expect 401"},
}

func main() {
	target := flag.String("target", "http://localhost:8090", "base URL of the API")
	n := flag.Int("n", 500, "requests per endpoint")
	c := flag.Int("c", 10, "concurrent workers")
	flag.Parse()

	requests := defaultRequests
	if token := strings.TrimSpace(os.Getenv("LOAD_TEST_BEARER_TOKEN")); token != "" {
		requests = append(append([]request(nil), defaultRequests...), request{
			method: http.MethodGet,
			path:   "/api/v1/me",
			note:   "authenticated current-user profile",
			token:  token,
		})
	}

	client := &http.Client{Timeout: 15 * time.Second}

	var totalReqs, totalOK int64
	overallStart := time.Now()

	for _, req := range requests {
		statusCounts := map[int]int64{}
		var mu sync.Mutex
		var durations []time.Duration

		start := time.Now()
		var wg sync.WaitGroup
		sem := make(chan struct{}, *c)
		for i := 0; i < *n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				hreq, err := http.NewRequest(req.method, *target+req.path, bytes.NewReader([]byte(req.body)))
				if err != nil {
					return
				}
				if req.body != "" {
					hreq.Header.Set("Content-Type", "application/json")
				}
				if req.token != "" {
					hreq.Header.Set("Authorization", "Bearer "+req.token)
				}
				t0 := time.Now()
				resp, err := client.Do(hreq)
				d := time.Since(t0)
				atomic.AddInt64(&totalReqs, 1)
				if err != nil {
					mu.Lock()
					statusCounts[-1]++
					mu.Unlock()
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				atomic.AddInt64(&totalOK, 1)
				mu.Lock()
				statusCounts[resp.StatusCode]++
				durations = append(durations, d)
				mu.Unlock()
			}()
		}
		wg.Wait()
		elapsed := time.Since(start)

		fmt.Printf("\n=== %s %s (%s) ===\n", req.method, req.path, req.note)
		fmt.Printf("requests: %d  concurrency: %d  wall: %s\n", *n, *c, elapsed.Round(time.Millisecond))
		fmt.Printf("statuses: %s\n", formatStatuses(statusCounts))
		if len(durations) > 0 {
			sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
			fmt.Printf("latency  min %s  mean %s  p50 %s  p90 %s  p99 %s  max %s\n",
				round(durations[0]), round(mean(durations)), round(percentile(durations, 0.50)),
				round(percentile(durations, 0.90)), round(percentile(durations, 0.99)), round(durations[len(durations)-1]))
			fmt.Printf("throughput %.1f req/s\n", float64(len(durations))/elapsed.Seconds())
		}
	}

	fmt.Printf("\n=== OVERALL ===\n")
	fmt.Printf("total requests %d  ok %d  wall %s  aggregate %.1f req/s\n",
		totalReqs, totalOK, time.Since(overallStart).Round(time.Millisecond),
		float64(totalReqs)/time.Since(overallStart).Seconds())
}

func formatStatuses(m map[int]int64) string {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		label := fmt.Sprintf("%d", k)
		if k == -1 {
			label = "error"
		}
		out = append(out, fmt.Sprintf("%s:%d", label, m[k]))
	}
	return join(out, " ")
}

func join(parts []string, sep string) string {
	if len(parts) == 0 {
		return ""
	}
	s := parts[0]
	for _, p := range parts[1:] {
		s += sep + p
	}
	return s
}

func mean(ds []time.Duration) time.Duration {
	var sum time.Duration
	for _, d := range ds {
		sum += d
	}
	return sum / time.Duration(len(ds))
}

func percentile(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	i := int(float64(len(ds)) * p)
	if i >= len(ds) {
		i = len(ds) - 1
	}
	return ds[i]
}

func round(d time.Duration) string {
	switch {
	case d < time.Microsecond:
		return fmt.Sprintf("%dns", d.Nanoseconds())
	case d < time.Millisecond:
		return fmt.Sprintf("%dµs", d.Microseconds())
	case d < time.Second:
		return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000)
	default:
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
}
