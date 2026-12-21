package bootstrap

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/steveiliop56/ding"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/repository"
	"github.com/tinyauthapp/tinyauth/internal/service"
	"github.com/tinyauthapp/tinyauth/internal/test"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
	"go.uber.org/dig"
)

// The access logger is registered first in setupRouter so that requests a
// later middleware answers or aborts on its own still get an HTTP log line.
// This test boots the real router and checks that a CSRF rejection and the
// responses served by the UI middleware are each logged exactly once.
func TestSetupRouterLogsAbortedRequests(t *testing.T) {
	config, runtime := test.CreateTestConfigs(t)

	config.LabelProvider = "none"
	runtime.CSRFCookieName = "test-csrf"
	runtime.OAuthFlowCookieName = "test-oauth-flow"

	var buf bytes.Buffer

	log := logger.NewLogger().WithWriter(&buf).WithConfig(model.LogConfig{
		Level: "info",
		Json:  true,
		Streams: model.LogStreams{
			HTTP: model.LogStreamConfig{Enabled: true},
			App:  model.LogStreamConfig{Enabled: true},
		},
	})
	log.Init()

	tdb, err := test.NewTestDatabase()
	require.NoError(t, err)

	defer tdb.Close()

	storeFactory := service.NewStoreFactory(service.StoreFactoryInput{
		DatabaseType: model.DatabaseTypeSQLite,
		Database:     tdb.DB(),
	})

	store, err := storeFactory.ProvideStore()
	require.NoError(t, err)

	ctx := context.Background()

	app := &BootstrapApp{
		config:  config,
		runtime: runtime,
		log:     log,
		ctx:     ctx,
		ding:    ding.New(ctx),
		dig:     dig.New(),
		db:      tdb.DB(),
		dbtyp:   model.DatabaseTypeSQLite,
	}

	type utilityProvider struct {
		dig.Out

		Log          *logger.Logger
		Config       *model.Config
		Runtime      *model.RuntimeConfig
		Ding         *ding.Ding
		Ctx          context.Context
		Queries      repository.Store
		DatabaseType model.DatabaseType
		Database     *sql.DB
	}

	err = app.dig.Provide(func() utilityProvider {
		return utilityProvider{
			Log:          app.log,
			Config:       &app.config,
			Runtime:      &app.runtime,
			Ding:         app.ding,
			Ctx:          app.ctx,
			Queries:      store,
			DatabaseType: app.dbtyp,
			Database:     app.db,
		}
	})
	require.NoError(t, err)

	err = app.setupServices()
	require.NoError(t, err)

	err = app.setupRouter()
	require.NoError(t, err)

	tests := []struct {
		description    string
		method         string
		path           string
		expectedStatus int
	}{
		{
			description:    "CSRF rejection is logged",
			method:         http.MethodPost,
			path:           "/api/user/login",
			expectedStatus: http.StatusForbidden,
		},
		{
			description:    "UI middleware response is logged",
			method:         http.MethodGet,
			path:           "/robots.txt",
			expectedStatus: http.StatusOK,
		},
		{
			description:    "UI middleware SPA response is logged",
			method:         http.MethodGet,
			path:           "/",
			expectedStatus: http.StatusOK,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			buf.Reset()

			recorder := httptest.NewRecorder()
			app.router.ServeHTTP(recorder, httptest.NewRequest(test.method, test.path, nil))

			require.Equal(t, test.expectedStatus, recorder.Code)

			logLine := `"path":"` + test.path + `"`
			assert.Equal(t, 1, strings.Count(buf.String(), logLine))
			assert.Contains(t, buf.String(), `"status":`+strconv.Itoa(test.expectedStatus))
		})
	}
}
