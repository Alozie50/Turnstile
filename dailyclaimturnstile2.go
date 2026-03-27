package main

import (
    "bytes"
    "encoding/json"
    "fmt"
    "io"
    "math/rand"
    "net/http"
    "sync"
    "time"

    "crypto/tls"
    "github.com/quic-go/quic-go/http3"
)

// ────────────────────────────────────────────────
// CapSolver Configuration
// ────────────────────────────────────────────────
const (
    capSolverAPIKey   = "CAP-D1BB15F1E3A07B702B13A0028F012B35DF91B057E94901B8275531EAD454D89F"
    capSolverBaseURL  = "https://api.capsolver.com"
    turnstileSiteURL  = "https://zealy.io/cw/tokenpocket/questboard/25ab033d-5e2e-4b2c-b9a0-94f5272fde2b/ded9442e-3e7a-4453-8ed6-dd510d767e10"
    turnstileSiteKey  = "0x4AAAAAAA9xxWmJYaOq_CNN" // ← make sure this is correct & complete
)

// ────────────────────────────────────────────────
// CapSolver structs
// ────────────────────────────────────────────────
type CapSolverCreateTask struct {
    ClientKey string `json:"clientKey"`
    Task      struct {
        Type       string `json:"type"`
        WebsiteURL string `json:"websiteURL"`
        WebsiteKey string `json:"websiteKey"`
    } `json:"task"`
}

type CapSolverCreateResponse struct {
    ErrorID          int    `json:"errorId"`
    TaskID           string `json:"taskId"`
    ErrorDescription string `json:"errorDescription,omitempty"`
}

type CapSolverGetResult struct {
    Status           string `json:"status"`
    Solution         struct{ Token string `json:"token"` } `json:"solution"`
    ErrorID          int    `json:"errorId"`
    ErrorDescription string `json:"errorDescription,omitempty"`
}

// ────────────────────────────────────────────────
// Types & Config
// ────────────────────────────────────────────────
type AccountConfig struct {
    Cookies       map[string]string
    Payloads      []string
    TurnstileChan chan string
}

type Config struct {
    URLs     []string
    Accounts []AccountConfig
}

type Request struct {
    URL     string
    Payload string
    Cookies map[string]string
}

var (
    config = Config{
        URLs: []string{
            "https://api-v1.zealy.io/communities/tokenpocket/quests/v2/ded9442e-3e7a-4453-8ed6-dd510d767e10/claim",
        },
        Accounts: []AccountConfig{
	{
                Cookies: map[string]string{
                    "access_token":  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIxMGI2ODc1NC1lYTQzLTQ2MTQtODU2Ny00NzI0ZWJjMmFjNTciLCJhY2NvdW50VHlwZSI6ImVtYWlsIiwiZW1haWwiOiJuMWNob2xhc192MWxsYXJyZWFsQG91dGxvb2suY29tIiwibGFzdEVtYWlsQ2hlY2siOjE3NzM3ODQ2Mjg1NDgsImlhdCI6MTc3Mzc4NDYyOCwiZXhwIjoxNzc2Mzc2NjI4fQ.ecdqvr_KV3fwCd7Nn8IzPq-qwVnEHXNsU-hSU2oTrf4",
                    "user_metadata": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIxMGI2ODc1NC1lYTQzLTQ2MTQtODU2Ny00NzI0ZWJjMmFjNTciLCJpYXQiOjE3NzM3ODQ2MjgsImV4cCI6MTc3NjM3NjYyOH0.iz3QokXGlgy7SQi7AP90YuD9QDrF_CVqmvb9NBXR1KE",
                },
                Payloads: []string{
                    `{"taskValues":[{"taskId":"d5df11b5-3005-4af9-9d66-4da6ff8639e0","type":"visitLink"}]}`,
                },
            },
            {
                Cookies: map[string]string{
                    "access_token":  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIxNzU1ZTM2Yy02OWVjLTQyMzktOWY4Yi1lYjU1YjgxZGZmYjciLCJhY2NvdW50VHlwZSI6ImVtYWlsIiwiZW1haWwiOiJhZ3VlbWVrYTIwMjNAZ21haWwuY29tIiwibGFzdEVtYWlsQ2hlY2siOjE3NzI3NDA0MDEzNzksImlhdCI6MTc3Mjc0MDQwMSwiZXhwIjoxNzc1MzMyNDAxfQ.m6WoERlnvfmtkSnKQVY_cEcHFwb83suxVClmoK9frs8",
                    "user_metadata": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIxNzU1ZTM2Yy02OWVjLTQyMzktOWY4Yi1lYjU1YjgxZGZmYjciLCJpYXQiOjE3NzI3NDA0MDEsImV4cCI6MTc3NTMzMjQwMX0.e9X6TtfadCH4SjlbCBzu0ld6TLuhlgCKaB80i6gVWjg",
                },
                Payloads: []string{
                    `{"taskValues":[{"taskId":"d5df11b5-3005-4af9-9d66-4da6ff8639e0","type":"visitLink"}]}`,
                },
            },
            {
                Cookies: map[string]string{
                    "access_token":  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiI5NTlhZjg1MC0xZDg5LTQ3NjQtODk4MC0zNDRlZWFlY2U1YTkiLCJhY2NvdW50VHlwZSI6ImVtYWlsIiwiZW1haWwiOiJibGFxaXNoYmxhcTFAZ21haWwuY29tIiwibGFzdEVtYWlsQ2hlY2siOjE3NzM3MDEwODI1NjcsImlhdCI6MTc3MzcwMTA4MiwiZXhwIjoxNzc2MjkzMDgyfQ.vJfqYL_6KpiMf4cIVT4KFlmXTRGa3eYRPmYQMsCj0jU",
                    "user_metadata": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiI5NTlhZjg1MC0xZDg5LTQ3NjQtODk4MC0zNDRlZWFlY2U1YTkiLCJpYXQiOjE3NzM3MDEwODIsImV4cCI6MTc3NjI5MzA4Mn0.E15IhkWbEyyC4oToRUQ0o8i0PXWzH2PLWZ9JaXj664s",
                },
                Payloads: []string{
                    `{"taskValues":[{"taskId":"d5df11b5-3005-4af9-9d66-4da6ff8639e0","type":"visitLink"}]}`,
                },
            },
            {
                Cookies: map[string]string{
                    "access_token":  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiI2Njc2ZjNjYS1mZDUwLTQ0ODgtOTE0OC1iMWVjZDdkNDkyZmUiLCJhY2NvdW50VHlwZSI6ImVtYWlsIiwiZW1haWwiOiJoYW5kc29tZW1hbm55NDRAZ21haWwuY29tIiwibGFzdEVtYWlsQ2hlY2siOjE3NzM1ODkyNTczOTksImlhdCI6MTc3MzU4OTI1NywiZXhwIjoxNzc2MTgxMjU3fQ.U17eT7mLAWlsPc3VKXzl1l3qVxalusJPhjUkXXcdj6E",
                    "user_metadata": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiI2Njc2ZjNjYS1mZDUwLTQ0ODgtOTE0OC1iMWVjZDdkNDkyZmUiLCJpYXQiOjE3NzM1ODkyNTcsImV4cCI6MTc3NjE4MTI1N30.Zu63StwYT1d8lwhuihNkaIV_9wg6eL5jUHuHMnMGVY8",
                },
                Payloads: []string{
                    `{"taskValues":[{"taskId":"d5df11b5-3005-4af9-9d66-4da6ff8639e0","type":"visitLink"}]}`,
                },
            },
            {
                Cookies: map[string]string{
                    "access_token":  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIzNDZlYTg1MS03NzRjLTQ4YzktYmVjOC1mNmUyZDMyMzVlZjgiLCJhY2NvdW50VHlwZSI6ImVtYWlsIiwiZW1haWwiOiIxYmFpbGV5emltbWVybWFuMUBnbWFpbC5jb20iLCJsYXN0RW1haWxDaGVjayI6MTc3Mzc3NTE0NDk3OCwiaWF0IjoxNzczNzc1MTQ0LCJleHAiOjE3NzYzNjcxNDR9.1Cxho75SHkTC6VOlVZr9C6Z-IXO7WJfKJHuw0uUxnP0",
                    "user_metadata": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VySWQiOiIzNDZlYTg1MS03NzRjLTQ4YzktYmVjOC1mNmUyZDMyMzVlZjgiLCJpYXQiOjE3NzM3NzUxNDQsImV4cCI6MTc3NjM2NzE0NH0.x_UX7Vi8lH6x_4HgzM7B-jbyOF8VLs57DKd_FZ7VNZk",
                },
                Payloads: []string{
                    `{"taskValues":[{"taskId":"d5df11b5-3005-4af9-9d66-4da6ff8639e0","type":"visitLink"}]}`,
                },
            },            // Add more accounts here if needed
        },
    }

    startAt      = "19:57:00.000"     // token collection start time
    claimStartAt = "20:00:00.000"     // exact time to start firing claims

    tokenMultiplier            = 30
    tokenCollectTimeout        = 300 * time.Second
    concurrentSolvesPerAccount = 10

    roundDelayBetween = 500 * time.Millisecond // breathing room between rounds

    useTurnstile = true

    baseHeaders = map[string]string{
        "accept":             "application/json",
        "accept-language":    "en-US,en;q=0.9",
        "content-type":       "application/json",
        "origin":             "https://zealy.io",
        "referer":            "https://zealy.io/",
        "sec-ch-ua":          `"Chromium";v="137", "Not/A)Brand";v="24"`,
        "sec-ch-ua-mobile":   "?0",
        "sec-ch-ua-platform": `"Linux"`,
        "sec-fetch-dest":     "empty",
        "sec-fetch-mode":     "cors",
        "sec-fetch-site":     "same-site",
        "user-agent":         "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/137.0.0.0 Safari/537.36",
    }

    fallbackTransport = &http.Transport{
        TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
        MaxIdleConns:      100,
        MaxConnsPerHost:   100,
        IdleConnTimeout:   90 * time.Second,
        ForceAttemptHTTP2: true,
    }

    http3Transport = &http3.Transport{
        TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
    }

    sharedClient = &http.Client{
        Timeout:   15 * time.Second,
        Transport: newCompositeTransport(http3Transport, fallbackTransport),
    }
)

// ────────────────────────────────────────────────
// Transports
// ────────────────────────────────────────────────
type compositeTransport struct {
    http3 *http3.Transport
    http1 *http.Transport
}

func newCompositeTransport(h3 *http3.Transport, h1 *http.Transport) *compositeTransport {
    return &compositeTransport{http3: h3, http1: h1}
}

func (t *compositeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
    reqClone := req.Clone(req.Context())
    resp, err := t.http3.RoundTrip(reqClone)
    if err == nil && resp != nil {
        return resp, nil
    }
    return t.http1.RoundTrip(req)
}

// ────────────────────────────────────────────────
// Helpers
// ────────────────────────────────────────────────
func extractSubdomainFromURL(url string) string {
    parts := bytes.Split([]byte(url), []byte("/"))
    for i, part := range parts {
        if string(part) == "communities" && i+1 < len(parts) {
            return string(parts[i+1])
        }
    }
    return ""
}

func waitUntil(startTime string) error {
    loc, err := time.LoadLocation("America/New_York")
    if err != nil {
        return fmt.Errorf("timezone error: %v", err)
    }

    now := time.Now().In(loc)
    layout := "15:04:05.000"
    today := now.Format("2006-01-02")
    fullTimeStr := today + " " + startTime
    targetTime, err := time.ParseInLocation("2006-01-02 "+layout, fullTimeStr, loc)
    if err != nil {
        return fmt.Errorf("parse error: %v", err)
    }

    if targetTime.Before(now) {
        targetTime = targetTime.Add(24 * time.Hour)
    }

    waitDuration := time.Until(targetTime)
    fmt.Printf("Waiting %v until %s...\n", waitDuration.Round(time.Second), targetTime.Format("15:04:05.000 MST"))
    time.Sleep(waitDuration)
    return nil
}

// ────────────────────────────────────────────────
// CapSolver
// ────────────────────────────────────────────────
func solveTurnstile() (string, error) {
    createPayload := CapSolverCreateTask{ClientKey: capSolverAPIKey}
    createPayload.Task.Type = "AntiTurnstileTaskProxyLess"
    createPayload.Task.WebsiteURL = turnstileSiteURL
    createPayload.Task.WebsiteKey = turnstileSiteKey

    body, _ := json.Marshal(createPayload)
    resp, err := http.Post(capSolverBaseURL+"/createTask", "application/json", bytes.NewBuffer(body))
    if err != nil {
        return "", err
    }
    defer resp.Body.Close()

    var createRes CapSolverCreateResponse
    if err := json.NewDecoder(resp.Body).Decode(&createRes); err != nil {
        return "", err
    }
    if createRes.ErrorID != 0 {
        return "", fmt.Errorf("createTask: %s", createRes.ErrorDescription)
    }

    taskID := createRes.TaskID

    for attempt := 0; attempt < 600; attempt++ {
        time.Sleep(2 * time.Second)

        pollPayload := map[string]string{"clientKey": capSolverAPIKey, "taskId": taskID}
        pollBody, _ := json.Marshal(pollPayload)
        res, err := http.Post(capSolverBaseURL+"/getTaskResult", "application/json", bytes.NewBuffer(pollBody))
        if err != nil {
            continue
        }
        defer res.Body.Close()

        var result CapSolverGetResult
        if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
            continue
        }

        if result.Status == "ready" {
            return result.Solution.Token, nil
        }
        if result.ErrorID != 0 {
            return "", fmt.Errorf("task failed: %s", result.ErrorDescription)
        }
    }

    return "", fmt.Errorf("timeout (taskID: %s)", taskID)
}

func collectTokensForAccount(acc *AccountConfig, wg *sync.WaitGroup, errChan chan<- error) {
    defer wg.Done()

    needed := len(acc.Payloads) * tokenMultiplier
    tokens := make([]string, 0, needed)
    var mu sync.Mutex
    var solveWg sync.WaitGroup
    sem := make(chan struct{}, concurrentSolvesPerAccount)

    for i := 0; i < needed; i++ {
        sem <- struct{}{}
        solveWg.Add(1)
        go func() {
            defer func() { <-sem }()
            defer solveWg.Done()

            token, err := solveTurnstile()
            if err != nil {
                errChan <- err
                return
            }
            mu.Lock()
            tokens = append(tokens, token)
            mu.Unlock()
        }()
        time.Sleep(100 * time.Millisecond)
    }

    solveWg.Wait()

    if len(tokens) < needed {
        errChan <- fmt.Errorf("only got %d/%d tokens", len(tokens), needed)
        return
    }

    acc.TurnstileChan = make(chan string, len(tokens))
    for _, t := range tokens {
        acc.TurnstileChan <- t
    }
    close(acc.TurnstileChan)
}

// ────────────────────────────────────────────────
// Sending requests – fire and forget
// ────────────────────────────────────────────────
func sendRequest(req Request, results chan<- string) {
    httpReq, err := http.NewRequest("POST", req.URL, bytes.NewBufferString(req.Payload))
    if err != nil {
        results <- fmt.Sprintf("req create error %s: %v", req.URL, err)
        return
    }

    for k, v := range baseHeaders {
        httpReq.Header.Set(k, v)
    }
    for name, val := range req.Cookies {
        httpReq.AddCookie(&http.Cookie{Name: name, Value: val})
    }

    subdomain := extractSubdomainFromURL(req.URL)
    if subdomain != "" {
        httpReq.Header.Set("x-zealy-subdomain", subdomain)
    }

    start := time.Now()
    resp, err := sharedClient.Do(httpReq)
    if err != nil {
        results <- fmt.Sprintf("Failed %s: %v (%.3fs)", req.URL, err, time.Since(start).Seconds())
        return
    }
    defer resp.Body.Close()

    io.Copy(io.Discard, resp.Body)

    results <- fmt.Sprintf("Success %s: %d (%s) %.3fs", req.URL, resp.StatusCode, resp.Proto, time.Since(start).Seconds())
}

// ────────────────────────────────────────────────
// Main
// ────────────────────────────────────────────────
func main() {
    rand.Seed(time.Now().UnixNano())

    if err := waitUntil(startAt); err != nil {
        fmt.Println("startAt error:", err)
        return
    }

    results := make(chan string, 2000)
    errChan := make(chan error, 50)
    defer close(results)
    defer close(errChan)

    // 1. Collect tokens
    fmt.Println("Collecting tokens...")
    var tokenWg sync.WaitGroup
    for i := range config.Accounts {
        tokenWg.Add(1)
        go collectTokensForAccount(&config.Accounts[i], &tokenWg, errChan)
    }

    done := make(chan struct{})
    go func() { tokenWg.Wait(); close(done) }()

    select {
    case <-done:
        fmt.Println("Tokens collected")
    case <-time.After(tokenCollectTimeout):
        fmt.Println("Token collection timeout – continuing")
    }

    for {
        select {
        case err := <-errChan:
            fmt.Println("Token error:", err)
        default:
            goto tokensChecked
        }
    }
tokensChecked:

    // 2. Wait for exact claim time
    fmt.Printf("Waiting for claim burst time: %s\n", claimStartAt)
    if err := waitUntil(claimStartAt); err != nil {
        fmt.Println("claimStartAt error:", err)
        return
    }

    // 3. Background result printer
    go func() {
        for msg := range results {
            fmt.Println(msg)
        }
    }()

    // 4. Rounds – fire and forget
    for round := 1; round <= 400; round++ {
        fmt.Printf("\n──── Round %d (fire & forget) ────\n", round)

        var batch []Request

        for _, acc := range config.Accounts {
            for idx, url := range config.URLs {
                if idx >= len(acc.Payloads) {
                    continue
                }

                payload := acc.Payloads[idx]

                if useTurnstile && acc.TurnstileChan != nil {
                    select {
                    case token, ok := <-acc.TurnstileChan:
                        if ok && token != "" {
                            var p map[string]interface{}
                            if json.Unmarshal([]byte(payload), &p) == nil {
                                p["turnstileToken"] = token
                                if newB, err := json.Marshal(p); err == nil {
                                    payload = string(newB)
                                }
                            }
                        }
                    default:
                    }
                }

                batch = append(batch, Request{URL: url, Payload: payload, Cookies: acc.Cookies})
            }
        }

        if len(batch) == 0 {
            continue
        }

        fmt.Printf("Firing %d claims (no blocking)...\n", len(batch))

        for _, req := range batch {
            go sendRequest(req, results)

            // Optional: very small random delay to avoid looking too robotic
            // time.Sleep(time.Duration(rand.Intn(180)) * time.Millisecond)
        }

        // Breathing room between rounds
        time.Sleep(roundDelayBetween)
    }

    fmt.Println("\nAll rounds launched.")
    time.Sleep(45 * time.Second) // give time for late responses
    fmt.Println("Finished.")
}
