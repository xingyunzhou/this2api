package proxy

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/this2api/this2api/internal/config"
)

var detectClient = &http.Client{Timeout: 15 * time.Second}

// maxHTMLSize and maxJSSize limit response body reads to prevent memory issues.
const (
	maxHTMLSize = 1 << 20  // 1 MB
	maxJSSize   = 20 << 20 // 20 MB
)

// allowedAPIHostPrefix restricts detected URLs to the known API Gateway host ID.
// This prevents token leakage even if the upstream site is compromised with another
// AWS API Gateway URL in the same region.
const allowedAPIHostPrefix = "https://8zfv9zcp4l.execute-api.us-east-1.amazonaws.com/"

// DetectAPIBase fetches the thisorthis.ai frontend, extracts the JS bundle,
// and finds the latest API Gateway base URL.
// Returns the detected URL or an error.
func DetectAPIBase() (string, error) {
	// Step 1: fetch the HTML to find the JS bundle path
	req, err := http.NewRequest("GET", "https://thisorthis.ai", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", headersTemplate["User-Agent"])

	resp, err := detectClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch thisorthis.ai: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("thisorthis.ai returned status %d", resp.StatusCode)
	}

	htmlBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxHTMLSize))
	if err != nil {
		return "", fmt.Errorf("failed to read HTML: %w", err)
	}
	html := string(htmlBytes)

	// Find JS bundle path: /static/js/main.XXXXX.js
	jsRe := regexp.MustCompile(`src="/static/js/(main\.[a-f0-9]+\.js)"`)
	jsMatch := jsRe.FindStringSubmatch(html)
	if len(jsMatch) < 2 {
		return "", fmt.Errorf("could not find main JS bundle in HTML")
	}
	jsURL := "https://thisorthis.ai/static/js/" + jsMatch[1]

	// Step 2: fetch the JS bundle and extract API Gateway URLs
	jsReq, err := http.NewRequest("GET", jsURL, nil)
	if err != nil {
		return "", err
	}
	jsReq.Header.Set("User-Agent", headersTemplate["User-Agent"])

	jsResp, err := detectClient.Do(jsReq)
	if err != nil {
		return "", fmt.Errorf("failed to fetch JS bundle: %w", err)
	}
	defer jsResp.Body.Close()

	if jsResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("JS bundle returned status %d", jsResp.StatusCode)
	}

	jsBytes, err := io.ReadAll(io.LimitReader(jsResp.Body, maxJSSize))
	if err != nil {
		return "", fmt.Errorf("failed to read JS bundle: %w", err)
	}
	jsContent := string(jsBytes)

	// Extract all API Gateway URLs
	apiRe := regexp.MustCompile(`https://[a-z0-9]+\.execute-api\.[a-z0-9-]+\.amazonaws\.com/[a-z0-9-]+`)
	matches := apiRe.FindAllString(jsContent, -1)
	if len(matches) == 0 {
		return "", fmt.Errorf("no API Gateway URL found in JS bundle")
	}

	// Filter to allowed host only (security: pin to known API Gateway ID to prevent token leakage)
	var filtered []string
	for _, m := range matches {
		if strings.HasPrefix(m, allowedAPIHostPrefix) {
			filtered = append(filtered, m)
		}
	}
	if len(filtered) == 0 {
		return "", fmt.Errorf("no API Gateway URL matching allowed host found")
	}

	// Deduplicate
	seen := make(map[string]bool)
	var unique []string
	for _, m := range filtered {
		if !seen[m] {
			seen[m] = true
			unique = append(unique, m)
		}
	}

	// Pick the highest version (e.g., prod-v2 over prod-v1)
	best := unique[0]
	for _, m := range unique[1:] {
		if compareAPIVersion(m, best) > 0 {
			best = m
		}
	}

	return best, nil
}

// compareAPIVersion compares two API URLs by their numeric version suffix.
// e.g., "prod-v2" vs "prod-v10" → compares 2 vs 10 numerically.
func compareAPIVersion(a, b string) int {
	va := extractVersionNum(a)
	vb := extractVersionNum(b)
	if va > vb {
		return 1
	}
	if va < vb {
		return -1
	}
	return 0
}

// extractVersionNum extracts the numeric version from a URL path suffix like "prod-v2" → 2.
func extractVersionNum(url string) int {
	parts := strings.Split(url, "/")
	if len(parts) == 0 {
		return 0
	}
	suffix := parts[len(parts)-1] // e.g., "prod-v2"
	re := regexp.MustCompile(`v(\d+)$`)
	m := re.FindStringSubmatch(suffix)
	if len(m) < 2 {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// AutoDetectAndUpdate detects the API base and updates the config if changed.
// Logs results but does not fail fatally — falls back to configured value.
// This is called once at startup before any concurrent reads.
func AutoDetectAndUpdate() {
	if !config.C.ThisOrThis.AutoDetect {
		slog.Info("API auto-detect disabled")
		return
	}

	slog.Info("auto-detecting ThisOrThis API base...")
	detected, err := DetectAPIBase()
	if err != nil {
		slog.Warn("API auto-detect failed, using configured value", "error", err, "api_base", config.C.ThisOrThis.APIBase)
		return
	}

	if detected == config.C.ThisOrThis.APIBase {
		slog.Info("API auto-detect confirmed current config", "api_base", detected)
	} else {
		slog.Warn("API base URL changed, updating config", "old", config.C.ThisOrThis.APIBase, "new", detected)
		config.C.ThisOrThis.APIBase = detected
	}
}
