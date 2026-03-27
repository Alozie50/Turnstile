package main

import (
    "bytes"
    "crypto/tls"
    "fmt"
    "io"
    "net/http"
    "sync"
    "time"

    "github.com/quic-go/quic-go/http3"
)

// AccountConfig holds configuration for each account
type AccountConfig struct {
    Cookies  map[string]string
    Payloads []string
}

// Config holds all account configurations and URLs
type Config struct {
    URLs     []string
    Accounts []AccountConfig
}

var (
    config = Config{
        URLs: []string{
            "https://api-v1.zealy.io/communities/granawin/quests/v2/527180d2-bdb2-4b38-a239-0318c6752883/claim",
            "https://api-v1.zealy.io/communities/granawin/quests/v2/aa80d79b-e34e-4638-b365-20423bb03789/claim",
            "https://api-v1.zealy.io/communities/granawin/quests/v2/880be84f-f97b-4330-b445-8b13b21e78b5/claim",
        },
        Accounts: []AccountConfig{
            //black
            {
                Cookies: map[string]string{
                    "access_token":  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIxMGI2ODc1NC1lYTQzLTQ2MTQtODU2Ny00NzI0ZWJjMmFjNTciLCJhY2NvdW50VHlwZSI6ImVtYWlsIiwiZW1haWwiOiJuMWNob2xhc192MWxsYXJyZWFsQG91dGxvb2suY29tIiwibGFzdEVtYWlsQ2hlY2siOjE3NzExOTgwNzM0OTksImlhdCI6MTc3MTE5ODA3MywiZXhwIjoxNzczNzkwMDczfQ.DRzwmmCdNWWpea18CFt1bbODUdJWtvwynfL5yhRhWto",
                    "user_metadata": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIxMGI2ODc1NC1lYTQzLTQ2MTQtODU2Ny00NzI0ZWJjMmFjNTciLCJpYXQiOjE3NzExOTgwNzMsImV4cCI6MTc3Mzc5MDA3M30.AjAOVfcL3nHzC6NZo8t1MaWiq3aG6-S0aBWLM4Qt03o",
                },
                Payloads: []string{
                    `{"taskValues":[{"taskId":"43240a46-dc49-4115-9ed3-f71c31b23820","type":"visitLink"}]}`,
                    `{"taskValues":[{"taskId":"a7daa4ec-16b8-47e7-a905-8a9cb5ff4d2a","fileUrls":["https://zealy-webapp-images-prod.s3.eu-west-1.amazonaws.com/public/users/12576ae2-dba8-4350-a9f7-3cff34f12a6f/b6c14936-8fd0-4e9f-84d9-2c776a90adcb-b6227cfc-3a04-4689-bb5f-0c7f5ef3bac4-1000330240.jpg"],"type":"file"}]}`,
                    `{"taskValues":[{"taskId":"e45867ed-238a-4013-9340-d4434ab3a635","fileUrls":["https://zealy-webapp-images-prod.s3.eu-west-1.amazonaws.com/public/users/12576ae2-dba8-4350-a9f7-3cff34f12a6f/a627185d-5da2-4132-bb8b-32dabc7d735a-b6227cfc-3a04-4689-bb5f-0c7f5ef3bac4-1000330240.jpg"],"type":"file"}]}`,
                },
            },
        },
    }

    startAt    = "14:36:00.000" // Eastern Time
    delay      = 10 * time.Millisecond
    batchSize  = 10 // Number of accounts to process in each batch
    batchDelay = 200 * time.Millisecond // Delay between batches

    baseHeaders = map[string]string{
        "accept":          "application/json",
        "accept-language": "en-US,en;q=0.9",
        "content-type":    "application/json",
        "origin":          "https://zealy.io",
        "referer":         "https://zealy.io/",
        "sec-ch-ua":       `"Chromium";v="137", "Not/A)Brand";v="24"`,
        "sec-ch-ua-mobile": "?0",
        "sec-ch-ua-platform": `"Linux"`,
        "sec-fetch-dest":  "empty",
        "sec-fetch-mode":  "cors",
        "sec-fetch-site":  "same-site",
        "user-agent":      "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36",
    }

    // HTTP/1.1 and HTTP/2 Client Transport (used for fallback)
    fallbackTransport = &http.Transport{
        TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
        MaxIdleConns:      100,
        MaxConnsPerHost:   100,
        IdleConnTimeout:   90 * time.Second,
        ForceAttemptHTTP2: true,
    }

    // HTTP/3 Client Transport (uses http3.Transport, the correct type)
    http3Transport = &http3.Transport{
        TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
        // Optional: Enable datagrams if needed
        // EnableDatagrams: true,
    }

    // The shared client uses a composite transport to attempt HTTP/3 first, then falls back to HTTP/2/1.1.
    sharedClient = &http.Client{
        Timeout:   1000 * time.Millisecond,
        Transport: newCompositeTransport(http3Transport, fallbackTransport),
    }
)

// New type and function to combine HTTP/3 and HTTP/1/2 transports
type compositeTransport struct {
    http3 *http3.Transport
    http1 *http.Transport
}

func newCompositeTransport(h3 *http3.Transport, h1 *http.Transport) *compositeTransport {
    return &compositeTransport{
        http3: h3,
        http1: h1,
    }
}

// RoundTrip implements the http.RoundTripper interface
func (t *compositeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
    // 1. Try HTTP/3 first (clone req to avoid consuming the original)
    reqClone := req.Clone(req.Context())
    resp, err := t.http3.RoundTrip(reqClone)
    if err == nil && resp != nil {
        return resp, nil
    }

    // 2. Fall back to the standard HTTP/1.1 & HTTP/2 transport.
    return t.http1.RoundTrip(req)
}

// Request represents a single request to be sent
type Request struct {
    URL     string
    Payload string
    Cookies map[string]string
}

// Extracts subdomain from URL
func extractSubdomainFromURL(url string) string {
    parts := bytes.Split([]byte(url), []byte("/"))
    for i, part := range parts {
        if string(part) == "communities" && i+1 < len(parts) {
            return string(parts[i+1])
        }
    }
    return ""
}

// Wait until specified start time
func waitUntil(startTime string) error {
    loc, err := time.LoadLocation("America/New_York")
    if err != nil {
        return fmt.Errorf("failed to load EST timezone: %v", err)
    }

    now := time.Now().In(loc)
    layout := "15:04:05.000"
    today := now.Format("2006-01-02")
    fullTimeStr := today + " " + startTime
    targetTime, err := time.ParseInLocation("2006-01-02 "+layout, fullTimeStr, loc)
    if err != nil {
        return fmt.Errorf("failed to parse start time: %v", err)
    }

    if targetTime.Before(now) {
        targetTime = targetTime.Add(24 * time.Hour)
    }

    waitDuration := time.Until(targetTime)
    fmt.Printf("Waiting %v to start...\n", waitDuration)
    time.Sleep(waitDuration)
    return nil
}

// Send single request
func sendRequest(req Request, wg *sync.WaitGroup, results chan<- string) {
    defer wg.Done()

    httpReq, err := http.NewRequest("POST", req.URL, bytes.NewBuffer([]byte(req.Payload)))
    if err != nil {
        results <- fmt.Sprintf("Error creating request for %s: %v", req.URL, err)
        return
    }

    // Add base headers
    for k, v := range baseHeaders {
        httpReq.Header.Set(k, v)
    }

    // Add cookies
    for name, value := range req.Cookies {
        httpReq.AddCookie(&http.Cookie{Name: name, Value: value})
    }

    // Add dynamic x-zealy-subdomain header
    subdomain := extractSubdomainFromURL(req.URL)
    if subdomain != "" {
        httpReq.Header.Set("x-zealy-subdomain", subdomain)
    }

    // Send request
    start := time.Now()
    resp, err := sharedClient.Do(httpReq)
    if err != nil {
        results <- fmt.Sprintf("Failed %s: %v, Time: %.4fs", req.URL, err, time.Since(start).Seconds())
        return
    }
    defer resp.Body.Close()

    // Check and report the protocol used for debugging
    protocol := "HTTP/1.1"
    if resp.ProtoMajor == 3 {
        protocol = "HTTP/3"
    } else if resp.ProtoMajor == 2 {
        protocol = "HTTP/2"
    }

    io.Copy(io.Discard, resp.Body)

    results <- fmt.Sprintf("Success %s: %d, Protocol: %s, Time: %.4fs", req.URL, resp.StatusCode, protocol, time.Since(start).Seconds())
}

// Process batch of requests
func processBatch(requests []Request, results chan<- string) {
    var wg sync.WaitGroup
    for _, req := range requests {
        wg.Add(1)
        go sendRequest(req, &wg, results)
        time.Sleep(delay)
    }
    wg.Wait()
}

func main() {
    // Wait for start time
    if err := waitUntil(startAt); err != nil {
        fmt.Println(err)
        return
    }

    results := make(chan string, 1000)
    defer close(results)

    // Start goroutine to print results
    go func() {
        for result := range results {
            fmt.Println(result)
        }
    }()

    // Main loop
    for j := 0; j < 6000; j++ {
        // Create batches
        for i := 0; i < len(config.Accounts); i += batchSize {
            end := i + batchSize
            if end > len(config.Accounts) {
                end = len(config.Accounts)
            }

            var batch []Request
            // Create requests for current batch of accounts
            for _, account := range config.Accounts[i:end] {
                for idx, url := range config.URLs {
                    if idx < len(account.Payloads) {
                        batch = append(batch, Request{
                            URL:     url,
                            Payload: account.Payloads[idx],
                            Cookies: account.Cookies,
                        })
                    }
                }
            }

            // Process batch
            processBatch(batch, results)
            time.Sleep(batchDelay)
        }
    }
}
