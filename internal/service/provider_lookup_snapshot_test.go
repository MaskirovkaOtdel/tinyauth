package service

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
)

// tryWriteLockDuringCallback starts a goroutine that tries to take the write
// lock and reports whether it succeeded within the timeout. A callback that
// runs while its service still holds the read lock can never observe the
// write lock being acquired, because sync.RWMutex blocks writers until every
// reader has released.
func tryWriteLockDuringCallback(mu *sync.RWMutex) (acquired chan struct{}, gotLock bool) {
	acquired = make(chan struct{})

	go func() {
		mu.Lock()
		defer mu.Unlock()
		close(acquired)
	}()

	select {
	case <-acquired:
		return acquired, true
	case <-time.After(2 * time.Second):
		return acquired, false
	}
}

func TestDockerServiceLookupRunsLocatorUnlocked(t *testing.T) {
	service := &DockerService{
		apps: map[string]model.App{
			"app": {Config: model.AppConfig{Domain: "app.example.com"}},
		},
	}

	lockHeldDuringCallback := false
	var acquired chan struct{}

	err := service.Lookup(func(name string, app *model.App) {
		assert.Equal(t, "app", name)
		assert.Equal(t, "app.example.com", app.Config.Domain)

		var gotLock bool
		acquired, gotLock = tryWriteLockDuringCallback(&service.mu)
		lockHeldDuringCallback = !gotLock
	})
	require.NoError(t, err)

	if !lockHeldDuringCallback {
		return
	}

	// Let the blocked writer finish now that Lookup has released its lock,
	// then report the failure.
	select {
	case <-acquired:
	case <-time.After(2 * time.Second):
	}
	t.Fatal("locator ran while the docker service held its read lock")
}

func TestKubernetesServiceLookupRunsLocatorUnlocked(t *testing.T) {
	service := newKubernetesServiceForTest()
	service.connected = true

	meta := ResourceMeta{Typ: ResourceTypeIngress, Name: "route", Namespace: "default"}
	service.addResource(ExtractionResult{
		Meta: &meta,
		Apps: map[string]model.App{
			"app": {Config: model.AppConfig{Domain: "app.example.com"}},
		},
	})

	lockHeldDuringCallback := false
	var acquired chan struct{}

	err := service.Lookup(func(name string, app *model.App) {
		assert.Equal(t, "app", name)
		assert.Equal(t, "app.example.com", app.Config.Domain)

		var gotLock bool
		acquired, gotLock = tryWriteLockDuringCallback(&service.mu)
		lockHeldDuringCallback = !gotLock
	})
	require.NoError(t, err)

	if !lockHeldDuringCallback {
		return
	}

	// Let the blocked writer finish now that Lookup has released its lock,
	// then report the failure.
	select {
	case <-acquired:
	case <-time.After(2 * time.Second):
	}
	t.Fatal("locator ran while the kubernetes service held its read lock")
}
