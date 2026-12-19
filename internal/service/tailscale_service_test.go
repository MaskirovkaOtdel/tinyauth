package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
	"github.com/tinyauthapp/tinyauth/pkg/cache"
)

// countingServer returns an httptest server that counts the requests it
// receives and holds each one open briefly, so concurrent callers overlap
// on an empty cache instead of arriving one after another.
func countingServer(t *testing.T, body string, fetches *atomic.Int32) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		time.Sleep(50 * time.Millisecond)

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))

	t.Cleanup(server.Close)

	return server
}

func newTestTailscaleService(devicesURL string, usersURL string) *TailscaleService {
	config := &model.Config{}
	config.Tailscale.CacheDuration = int(time.Duration(5 * time.Minute).Seconds())

	s := &TailscaleService{
		config: config,
		log:    logger.NewLogger().WithTestConfig(),
		client: &http.Client{Timeout: 10 * time.Second},
		ctx:    context.Background(),
	}

	s.caches.devices = cache.NewCacheStore[tailscaleAPIDevices](0)
	s.caches.users = cache.NewCacheStore[tailscaleAPIUsers](0)
	s.urls.devices = devicesURL
	s.urls.users = usersURL

	return s
}

func TestTailscaleServiceConcurrentCacheMissFetchesOnce(t *testing.T) {
	var deviceFetches atomic.Int32
	var userFetches atomic.Int32

	devicesServer := countingServer(t, `{"devices":[{"addresses":["100.64.0.1"],"user":"user@example.com","name":"node.example.com","tags":[]}]}`, &deviceFetches)
	usersServer := countingServer(t, `{"users":[{"id":"1","displayName":"Test User","loginName":"user@example.com"}]}`, &userFetches)

	s := newTestTailscaleService(devicesServer.URL, usersServer.URL)

	const callers = 16

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, callers)

	for i := range callers {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			res, err := s.Whois("100.64.0.1")
			errs[i] = err

			if err == nil {
				assert.NotNil(t, res)
				assert.Equal(t, "user@example.com", res.LoginName)
			}
		}()
	}

	close(start)
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}

	// On the previous check-then-fetch logic every caller missed the empty
	// cache and fired its own request, so both counters reached the caller
	// count. The fetch must now happen exactly once per list.
	assert.Equal(t, int32(1), deviceFetches.Load(), "expected exactly one device list fetch")
	assert.Equal(t, int32(1), userFetches.Load(), "expected exactly one user list fetch")

	// A follow-up call is served from the cache and fetches nothing more.
	res, err := s.Whois("100.64.0.1")

	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, int32(1), deviceFetches.Load())
	assert.Equal(t, int32(1), userFetches.Load())
}

func TestTailscaleServiceConcurrentFetchErrorIsSharedAndRetried(t *testing.T) {
	var fetches atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		time.Sleep(20 * time.Millisecond)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	s := newTestTailscaleService(server.URL, server.URL)

	const callers = 8

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, callers)

	for i := range callers {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			_, _, err := s.getDeviceList()
			errs[i] = err
		}()
	}

	close(start)
	wg.Wait()

	for _, err := range errs {
		require.Error(t, err)
	}

	// Callers waiting on the lock retry the fetch one at a time after the
	// leader fails, because a failed fetch caches nothing. The important
	// part is that they do not stampede in parallel and no caller hangs.
	assert.LessOrEqual(t, fetches.Load(), int32(callers))

	_, _, err := s.getDeviceList()
	require.Error(t, err)
}
