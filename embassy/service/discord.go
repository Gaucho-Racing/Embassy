package service

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
	"github.com/gaucho-racing/embassy/embassy/config"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
)

var Discord *discordgo.Session

// RequiredChannelPermissions is what Embassy needs in a channel to mirror
// messages into it and read the messages it mirrors out.
const RequiredChannelPermissions int64 = discordgo.PermissionViewChannel |
	discordgo.PermissionSendMessages |
	discordgo.PermissionReadMessageHistory |
	discordgo.PermissionAttachFiles |
	discordgo.PermissionManageWebhooks

func ConnectDiscord() error {
	dg, err := discordgo.New("Bot " + config.DiscordToken)
	if err != nil {
		return err
	}
	dg.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages | discordgo.IntentsMessageContent
	Discord = dg
	logger.SugarLogger.Infoln("Created Discord session")
	return nil
}

func MissingPermissionNames(granted int64) []string {
	names := []struct {
		bit  int64
		name string
	}{
		{discordgo.PermissionViewChannel, "View Channel"},
		{discordgo.PermissionSendMessages, "Send Messages"},
		{discordgo.PermissionReadMessageHistory, "Read Message History"},
		{discordgo.PermissionAttachFiles, "Attach Files"},
		{discordgo.PermissionManageWebhooks, "Manage Webhooks"},
	}
	if granted&discordgo.PermissionAdministrator != 0 {
		return nil
	}
	missing := []string{}
	for _, n := range names {
		if granted&n.bit == 0 {
			missing = append(missing, n.name)
		}
	}
	return missing
}

func GetChannel(channelID string) (*discordgo.Channel, error) {
	if channel, err := Discord.State.Channel(channelID); err == nil {
		return channel, nil
	}
	return Discord.Channel(channelID)
}

func GetGuildName(guildID string) string {
	if guild, err := Discord.State.Guild(guildID); err == nil && guild.Name != "" {
		return guild.Name
	}
	guild, err := Discord.Guild(guildID)
	if err != nil {
		logger.SugarLogger.Errorf("failed to fetch guild %s: %v", guildID, err)
		return ""
	}
	return guild.Name
}

// SendNotice posts a system message as the bot itself, with every mention
// type disabled so a label can never ping anyone.
func SendNotice(channelID, content string) {
	_, err := Discord.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content:         content,
		AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	})
	if err != nil {
		logger.SugarLogger.Errorf("failed to send notice to %s: %v", channelID, err)
	}
}

func JumpURL(guildID, channelID, messageID string) string {
	return fmt.Sprintf("https://discord.com/channels/%s/%s/%s", guildID, channelID, messageID)
}

func restErrorCode(err error) int {
	restErr, ok := err.(*discordgo.RESTError)
	if !ok || restErr.Message == nil {
		return 0
	}
	return restErr.Message.Code
}
