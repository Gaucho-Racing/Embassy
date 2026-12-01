package config

import (
	"os"
	"time"
)

const Name = "embassy"
const Version = "0.1.0"

var Env = os.Getenv("ENV")
var Port = os.Getenv("PORT")

var DatabaseHost = os.Getenv("DATABASE_HOST")
var DatabasePort = os.Getenv("DATABASE_PORT")
var DatabaseUser = os.Getenv("DATABASE_USER")
var DatabasePassword = os.Getenv("DATABASE_PASSWORD")
var DatabaseName = os.Getenv("DATABASE_NAME")

var DiscordToken = os.Getenv("DISCORD_TOKEN")

// DiscordHomeGuild is the internal (company) server. Invites can only be
// created from channels in this guild and only accepted from other guilds.
var DiscordHomeGuild = os.Getenv("DISCORD_HOME_GUILD")
var HomeLabel = os.Getenv("HOME_LABEL")

var InviteTTL = os.Getenv("INVITE_TTL")
var MessageMapRetention = os.Getenv("MESSAGE_MAP_RETENTION")
var MaxAttachmentBytes = os.Getenv("MAX_ATTACHMENT_BYTES")

var InviteTTLDuration time.Duration
var MessageMapRetentionDuration time.Duration
var MaxAttachmentBytesLimit int64

func IsProduction() bool {
	return Env == "PROD"
}

func FormattedNameWithVersion() string {
	return Name + " v" + Version
}
