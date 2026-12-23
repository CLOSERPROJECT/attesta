package identity

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// LoadKeys puts into the environment what Bootstrap wrote down, over any stale
// value already there. No file is no error: a soft-skipped bootstrap leaves none.
func LoadKeys() error {
	return loadKeysFile(keysFile())
}

func loadKeysFile(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// Treats HTTP 200 or 401 as ready (Appwrite may answer 401 before auth is configured).
// timeoutSec 0 is a no-op success.
func WaitReady(ctx context.Context, client *http.Client, healthURL string, timeoutSec int) error {
	healthURL = strings.TrimSpace(healthURL)
	if healthURL == "" {
		return fmt.Errorf("prepare: wait for Appwrite requires a health URL")
	}
	if timeoutSec < 0 {
		return fmt.Errorf("prepare: ATTESTA_APPWRITE_READY_TIMEOUT_SECONDS must be a non-negative integer")
	}
	if timeoutSec == 0 {
		return nil
	}
	if client == nil {
		client = http.DefaultClient
	}

	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	log.Printf("waiting for Appwrite at %s", healthURL)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("prepare: Appwrite did not become ready at %s within %ds", healthURL, timeoutSec)
		}
		code, err := probeAppwriteHealth(ctx, client, healthURL)
		if err == nil && (code == http.StatusOK || code == http.StatusUnauthorized) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func probeAppwriteHealth(ctx context.Context, client *http.Client, healthURL string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}
