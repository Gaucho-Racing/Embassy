package commands

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
	"github.com/gaucho-racing/embassy/embassy/service"
)

func InitializeBot() error {
	if service.Discord == nil {
		return fmt.Errorf("Discord session is not initialized")
	}
	service.Discord.AddHandler(OnReady)
	service.Discord.AddHandler(OnMessageCreate)
	service.Discord.AddHandler(OnMessageUpdate)
	service.Discord.AddHandler(OnMessageDelete)
	service.Discord.AddHandler(OnMessageDeleteBulk)
	service.Discord.AddHandler(OnChannelDelete)
	service.Discord.AddHandler(OnGuildDelete)
	service.Discord.AddHandler(OnInteractionCreate)
	if err := service.Discord.Open(); err != nil {
		return fmt.Errorf("open Discord gateway: %w", err)
	}
	if _, err := service.Discord.ApplicationCommandBulkOverwrite(service.Discord.State.User.ID, "", applicationCommands); err != nil {
		return fmt.Errorf("register application commands: %w", err)
	}
	logger.SugarLogger.Infof("Discord bot is now running as %s", service.Discord.State.User.Username)
	return nil
}

func OnReady(s *discordgo.Session, r *discordgo.Ready) {
	logger.SugarLogger.Infof("Discord gateway ready in %d guilds", len(r.Guilds))
}

func OnMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	service.RelayMessageCreate(m.Message)
}

func OnMessageUpdate(s *discordgo.Session, m *discordgo.MessageUpdate) {
	service.RelayMessageUpdate(m.Message)
}

func OnMessageDelete(s *discordgo.Session, m *discordgo.MessageDelete) {
	service.RelayMessageDelete(m.ChannelID, m.ID)
}

func OnMessageDeleteBulk(s *discordgo.Session, m *discordgo.MessageDeleteBulk) {
	for _, id := range m.Messages {
		service.RelayMessageDelete(m.ChannelID, id)
	}
}

func OnChannelDelete(s *discordgo.Session, c *discordgo.ChannelDelete) {
	service.HandleChannelDeleted(c.ID)
}

// OnGuildDelete fires both for outages and for the bot being removed; only
// the latter (Unavailable=false) should tear down links.
func OnGuildDelete(s *discordgo.Session, g *discordgo.GuildDelete) {
	if g.Unavailable {
		logger.SugarLogger.Warnf("guild %s became unavailable", g.ID)
		return
	}
	logger.SugarLogger.Infof("removed from guild %s", g.ID)
	service.HandleGuildRemoved(g.ID)
}

func OnInteractionCreate(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	data := i.ApplicationCommandData()
	if data.Name != embassyCommandName || len(data.Options) == 0 {
		return
	}
	sub := data.Options[0]
	switch sub.Name {
	case "invite":
		Invite(s, i, sub)
	case "accept":
		Accept(s, i, sub)
	case "label":
		Label(s, i, sub)
	case "status":
		Status(s, i)
	case "unlink":
		Unlink(s, i)
	case "ping":
		Ping(s, i)
	}
}

func respondEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content:         content,
			Flags:           discordgo.MessageFlagsEphemeral,
			AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}},
		},
	})
	if err != nil {
		logger.SugarLogger.Errorf("failed to respond to interaction %s: %v", i.ID, err)
	}
}

func interactionUserID(i *discordgo.InteractionCreate) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.ID
	}
	if i.User != nil {
		return i.User.ID
	}
	return ""
}
