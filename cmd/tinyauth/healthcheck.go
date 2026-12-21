package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/tinyauthapp/paerser/cli"
	"github.com/tinyauthapp/tinyauth/internal/model"
	"github.com/tinyauthapp/tinyauth/internal/utils/logger"
)

type healthzResponse struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
}

// healthcheckURL resolves the URL the healthcheck probes from the loaded
// configuration, which is the same configuration the server itself runs
// with. An explicit URL passed as an argument always wins.
func healthcheckURL(cfg *model.Config, args []string) string {
	if len(args) > 0 {
		return args[0]
	}

	address := cfg.Server.Address

	// a wildcard listen address cannot be dialed, probe the loopback instead
	if address == "" || address == "0.0.0.0" || address == "::" {
		address = "127.0.0.1"
	}

	return "http://" + net.JoinHostPort(address, strconv.Itoa(cfg.Server.Port))
}

func healthcheckCmd(tconfig *model.Config, loaders []cli.ResourceLoader) *cli.Command {
	return &cli.Command{
		Name:          "healthcheck",
		Description:   "Perform a health check",
		Configuration: tconfig,
		Resources:     loaders,
		AllowArg:      true,
		Run: func(args []string) error {
			log := logger.NewLogger().WithSimpleConfig()
			log.Init()

			appUrl := healthcheckURL(tconfig, args)

			if appUrl == "" {
				return errors.New("Could not determine app URL")
			}

			log.App.Info().Str("app_url", appUrl).Msg("Performing health check")

			client := http.Client{
				Timeout: 30 * time.Second,
			}

			req, err := http.NewRequest("GET", appUrl+"/api/healthz", nil)

			if err != nil {
				return fmt.Errorf("failed to create request: %w", err)
			}

			resp, err := client.Do(req)

			if err != nil {
				return fmt.Errorf("failed to perform request: %w", err)
			}

			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("service is not healthy, got: %s", resp.Status)
			}

			defer resp.Body.Close()

			var healthResp healthzResponse

			body, err := io.ReadAll(resp.Body)

			if err != nil {
				return fmt.Errorf("failed to read response: %w", err)
			}

			err = json.Unmarshal(body, &healthResp)

			if err != nil {
				return fmt.Errorf("failed to decode response: %w", err)
			}

			log.App.Info().Interface("response", healthResp).Msg("Tinyauth is healthy")

			return nil
		},
	}
}
