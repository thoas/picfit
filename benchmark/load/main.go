// Command load is the load generator of the benchmark (see benchmark/run.py).
//
// Each request gets a unique source URL, so that neither picfit (which shares
// the processing of identical concurrent requests) nor imgproxy serve a
// request from the work done for another one. It prints a JSON summary.
//
//	load -serve benchmark/images -addr 127.0.0.1:8090
//	load -u 'http://127.0.0.1:3001/display?url={SRCQ}&op=resize&w=800' \
//	    -src http://127.0.0.1:8090/large.jpg -c 8 -d 15s
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	serve := flag.String("serve", "", "serve the files of this directory instead of generating load")
	addr := flag.String("addr", "127.0.0.1:8090", "address of the file server")
	tmpl := flag.String("u", "", "URL template: {SRC} is replaced by the source URL, {SRCQ} by its query-escaped form")
	src := flag.String("src", "", "source URL")
	conc := flag.Int("c", 1, "concurrent requests")
	dur := flag.Duration("d", 15*time.Second, "duration")
	unique := flag.Bool("unique", true, "unique source URL per request")
	flag.Parse()

	if *serve != "" {
		log.Fatal(http.ListenAndServe(*addr, http.FileServer(http.Dir(*serve))))
	}
	if *tmpl == "" || *src == "" {
		flag.Usage()
		os.Exit(2)
	}
	json.NewEncoder(os.Stdout).Encode(run(*tmpl, *src, *conc, *dur, *unique))
}

type result struct {
	RPS      float64     `json:"rps"`
	P50      float64     `json:"p50"`
	P95      float64     `json:"p95"`
	P99      float64     `json:"p99"`
	Codes    map[int]int `json:"codes"`
	Requests int         `json:"requests"`
	AvgBytes int64       `json:"avg_bytes"`
}

func run(tmpl, src string, conc int, dur time.Duration, unique bool) result {
	client := &http.Client{
		Timeout:   60 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: 256},
	}
	var (
		n         atomic.Int64
		mu        sync.Mutex
		latencies []float64
		codes     = map[int]int{}
		size      int64
		wg        sync.WaitGroup
		start     = time.Now()
		deadline  = start.Add(dur)
	)
	for range conc {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				s := src
				if unique {
					s = fmt.Sprintf("%s?r=%d-%d", src, time.Now().UnixNano(), n.Add(1))
				}
				u := strings.ReplaceAll(tmpl, "{SRCQ}", url.QueryEscape(s))
				u = strings.ReplaceAll(u, "{SRC}", s)

				t := time.Now()
				code, b := 0, int64(0)
				if resp, err := client.Get(u); err == nil {
					b, _ = io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
					code = resp.StatusCode
				}
				elapsed := time.Since(t).Seconds()

				mu.Lock()
				latencies = append(latencies, elapsed)
				codes[code]++
				if code == http.StatusOK {
					size += b
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	total := time.Since(start).Seconds()
	slices.Sort(latencies)
	quantile := func(q float64) float64 {
		if len(latencies) == 0 {
			return 0
		}
		return latencies[min(len(latencies)-1, int(q*float64(len(latencies))))]
	}
	ok := codes[http.StatusOK]
	return result{
		RPS:      float64(ok) / total,
		P50:      quantile(.5),
		P95:      quantile(.95),
		P99:      quantile(.99),
		Codes:    codes,
		Requests: len(latencies),
		AvgBytes: size / int64(max(ok, 1)),
	}
}
