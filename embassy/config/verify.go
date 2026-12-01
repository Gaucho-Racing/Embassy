package config

import (
	"strconv"
	"time"

	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
)

func Verify() {
	if Env == "" {
		Env = "PROD"
		logger.SugarLogger.Infof("ENV is not set, defaulting to %s", Env)
	}
	if Port == "" {
		Port = "9999"
		logger.SugarLogger.Infof("PORT is not set, defaulting to %s", Port)
	}
	if DatabaseHost == "" {
		DatabaseHost = "localhost"
		logger.SugarLogger.Infof("DATABASE_HOST is not set, defaulting to %s", DatabaseHost)
	}
	if DatabasePort == "" {
		DatabasePort = "5432"
		logger.SugarLogger.Infof("DATABASE_PORT is not set, defaulting to %s", DatabasePort)
	}
	if DatabaseUser == "" {
		DatabaseUser = "postgres"
		logger.SugarLogger.Infof("DATABASE_USER is not set, defaulting to %s", DatabaseUser)
	}
	if DatabasePassword == "" {
		DatabasePassword = "password"
		logger.SugarLogger.Infof("DATABASE_PASSWORD is not set, defaulting to %s", DatabasePassword)
	}
	if DatabaseName == "" {
		DatabaseName = "embassy"
		logger.SugarLogger.Infof("DATABASE_NAME is not set, defaulting to %s", DatabaseName)
	}
	if DiscordToken == "" {
		logger.SugarLogger.Fatal("DISCORD_TOKEN is required")
	}
	if DiscordHomeGuild == "" {
		logger.SugarLogger.Fatal("DISCORD_HOME_GUILD is required")
	}
	if HomeLabel == "" {
		HomeLabel = "Gaucho Racing"
		logger.SugarLogger.Infof("HOME_LABEL is not set, defaulting to %s", HomeLabel)
	}
	InviteTTLDuration = parseDurationOrFatal("INVITE_TTL", &InviteTTL, "24h")
	MessageMapRetentionDuration = parseDurationOrFatal("MESSAGE_MAP_RETENTION", &MessageMapRetention, "720h")
	if MaxAttachmentBytes == "" {
		MaxAttachmentBytes = "20971520"
		logger.SugarLogger.Infof("MAX_ATTACHMENT_BYTES is not set, defaulting to %s (20MiB)", MaxAttachmentBytes)
	}
	limit, err := strconv.ParseInt(MaxAttachmentBytes, 10, 64)
	if err != nil || limit <= 0 {
		logger.SugarLogger.Fatalf("MAX_ATTACHMENT_BYTES is not a valid positive integer")
	}
	MaxAttachmentBytesLimit = limit
}

func parseDurationOrFatal(key string, raw *string, fallback string) time.Duration {
	if *raw == "" {
		*raw = fallback
		logger.SugarLogger.Infof("%s is not set, defaulting to %s", key, fallback)
	}
	duration, err := time.ParseDuration(*raw)
	if err != nil || duration <= 0 {
		logger.SugarLogger.Fatalf("%s is not a valid positive duration: %q", key, *raw)
	}
	return duration
}
