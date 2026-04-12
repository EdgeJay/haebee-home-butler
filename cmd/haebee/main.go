package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
	"github.com/EdgeJay/haebee-home-butler/internal/gateway/telegram"
	"github.com/EdgeJay/haebee-home-butler/internal/utils"
)

func main() {
	// Bootstrap logger for startup errors before the real logger is available.
	bootstrap := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	runtimeCfg, err := config.LoadRuntimeConfig("config/runtime.yml")
	if err != nil {
		bootstrap.Error("failed to load runtime config",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}
	if err := config.ValidateRuntimeConfig(runtimeCfg); err != nil {
		bootstrap.Error("invalid runtime config",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}

	channelsCfg, err := config.LoadChannelsConfig("config/channels.yml")
	if err != nil {
		bootstrap.Error("failed to load channels config",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}
	if err := config.ValidateChannelsConfig(channelsCfg); err != nil {
		bootstrap.Error("invalid channels config",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}

	logger := gateway.NewLogger(gateway.ParseLevel(runtimeCfg.LogLevel))

	// generate random Telegram webhook secret at startup
	// since it only needs to be consistent for the lifetime of the process
	tgWebhookSecret, err := utils.RandomHex32()
	if err != nil {
		bootstrap.Error("failed to generate Telegram webhook secret",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}

	telegramAdapter := telegram.NewTelegramAdapter(
		channelsCfg.Telegram.Token,
		channelsCfg.Telegram.WebhookBaseURL,
		tgWebhookSecret,
		logger,
	)

	loop := &gateway.StubAgentLoop{}

	gw := gateway.New(gateway.Config{
		Port:              runtimeCfg.GatewayPort,
		WorkspaceUsersDir: "workspace/users",
		Channels:          channelsCfg,
	}, logger, loop)

	gw.RegisterAdapter(telegramAdapter)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := gw.Run(ctx); err != nil {
		logger.Error("gateway exited with error",
			slog.String("error", err.Error()),
		)
		os.Exit(1)
	}
}
