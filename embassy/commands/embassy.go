package commands

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/gaucho-racing/embassy/embassy/config"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
	"github.com/gaucho-racing/embassy/embassy/service"
)

const embassyCommandName = "embassy"

const maxLabelRunes = 40

var manageChannels int64 = discordgo.PermissionManageChannels

func labelOption(description string, required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{
		Type:        discordgo.ApplicationCommandOptionString,
		Name:        "label",
		Description: description,
		Required:    required,
		MaxLength:   maxLabelRunes,
	}
}

var applicationCommands = []*discordgo.ApplicationCommand{
	{
		Name:                     embassyCommandName,
		Description:              "Share this channel with another server",
		DefaultMemberPermissions: &manageChannels,
		Contexts:                 &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild},
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "invite",
				Description: "Create a one-time code another server can use to connect to this channel",
				Options: []*discordgo.ApplicationCommandOption{
					labelOption("Name shown next to this server's messages on their side (defaults to this server's name)", false),
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "accept",
				Description: "Connect this channel using an invite code",
				Options: []*discordgo.ApplicationCommandOption{
					{
						Type:        discordgo.ApplicationCommandOptionString,
						Name:        "code",
						Description: "The invite code you were given",
						Required:    true,
					},
					labelOption("Name shown next to this server's messages on their side (defaults to this server's name)", false),
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "label",
				Description: "Change the name shown next to this server's messages on the other side",
				Options: []*discordgo.ApplicationCommandOption{
					labelOption("New label, e.g. your company or team name", true),
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "status",
				Description: "Show which server this channel is connected to",
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "unlink",
				Description: "Disconnect this channel from the other server",
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "ping",
				Description: "Check that Embassy is online",
			},
		},
	},
}

func Invite(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	if !requireBridgeableChannel(s, i) {
		return
	}
	label := labelFromOption(sub, service.GetGuildName(i.GuildID))
	invite, err := service.CreateInvite(i.GuildID, i.ChannelID, label, interactionUserID(i))
	if errors.Is(err, service.ErrChannelAlreadyLinked) {
		respondEphemeral(s, i, "This channel is already connected to another server. Run `/embassy unlink` first.")
		return
	}
	if err != nil {
		logger.SugarLogger.Errorf("failed to create invite: %v", err)
		respondEphemeral(s, i, "Something went wrong creating the invite. Try again in a minute.")
		return
	}
	respondEphemeral(s, i, fmt.Sprintf(
		"Invite code: `%s` (single use, expires <t:%d:R>)\n\nSend it to an admin in the other server. Once Embassy is added there, they run `/embassy accept code:%s` in the channel they want to connect. Messages from this channel will show as **Name (%s)** on their side.",
		invite.Code, invite.ExpiresAt.Unix(), invite.Code, label,
	))
}

func Accept(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	if !requireBridgeableChannel(s, i) {
		return
	}
	code := sub.GetOption("code").StringValue()
	label := labelFromOption(sub, service.GetGuildName(i.GuildID))

	link, err := service.RedeemInvite(code, i.GuildID, i.ChannelID, label, interactionUserID(i))
	switch {
	case errors.Is(err, service.ErrInviteInvalid),
		errors.Is(err, service.ErrChannelAlreadyLinked),
		errors.Is(err, service.ErrInviterAlreadyLinked),
		errors.Is(err, service.ErrSameGuild):
		respondEphemeral(s, i, capitalize(err.Error())+".")
		return
	case err != nil:
		logger.SugarLogger.Errorf("failed to redeem invite: %v", err)
		respondEphemeral(s, i, "Something went wrong accepting the invite. Try again in a minute.")
		return
	}
	respondEphemeral(s, i, fmt.Sprintf("Connected to **%s**. Messages from this channel will show as **Name (%s)** on their side.", link.LabelA, link.LabelB))
	service.AnnounceLink(link)
}

func Label(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	link, ok := service.LinkForChannel(i.ChannelID)
	if !ok {
		respondEphemeral(s, i, "This channel isn't connected to another server.")
		return
	}
	self, _ := link.Sides(i.ChannelID)
	label := labelFromOption(sub, self.Label)
	if label == self.Label {
		respondEphemeral(s, i, fmt.Sprintf("The label is already **%s**.", label))
		return
	}
	updated, err := service.SetLinkLabel(link, i.ChannelID, label)
	if err != nil {
		logger.SugarLogger.Errorf("failed to update label on %s: %v", link.ID, err)
		respondEphemeral(s, i, "Something went wrong updating the label. Try again in a minute.")
		return
	}
	_, other := updated.Sides(i.ChannelID)
	respondEphemeral(s, i, fmt.Sprintf("Messages from this channel will now show as **Name (%s)**.", label))
	service.SendNotice(other.ChannelID, fmt.Sprintf("🏷️ **%s** is now **%s**.", self.Label, label))
}

func Status(s *discordgo.Session, i *discordgo.InteractionCreate) {
	link, ok := service.LinkForChannel(i.ChannelID)
	if !ok {
		respondEphemeral(s, i, "This channel isn't connected to another server.")
		return
	}
	self, other := link.Sides(i.ChannelID)
	respondEphemeral(s, i, fmt.Sprintf(
		"Connected to **%s** since <t:%d:D>.\nMessages from here show as **Name (%s)**; theirs show as **Name (%s)**.\n-# Link `%s`",
		other.Label, link.CreatedAt.Unix(), self.Label, other.Label, link.ID,
	))
}

func Unlink(s *discordgo.Session, i *discordgo.InteractionCreate) {
	link, ok := service.LinkForChannel(i.ChannelID)
	if !ok {
		respondEphemeral(s, i, "This channel isn't connected to another server.")
		return
	}
	if err := service.Unlink(link, "disconnected by an admin"); err != nil {
		logger.SugarLogger.Errorf("failed to unlink %s: %v", link.ID, err)
		respondEphemeral(s, i, "Something went wrong disconnecting. Try again in a minute.")
		return
	}
	_, other := link.Sides(i.ChannelID)
	respondEphemeral(s, i, fmt.Sprintf("Disconnected from **%s**.", other.Label))
}

func Ping(s *discordgo.Session, i *discordgo.InteractionCreate) {
	respondEphemeral(s, i, fmt.Sprintf("Pong from %s! (gateway latency **%dms**)", config.FormattedNameWithVersion(), s.HeartbeatLatency().Milliseconds()))
}

// requireBridgeableChannel checks the channel type and that Embassy holds the
// permissions it needs there, using the app_permissions Discord resolves for
// the interaction's channel.
func requireBridgeableChannel(s *discordgo.Session, i *discordgo.InteractionCreate) bool {
	channel, err := service.GetChannel(i.ChannelID)
	if err != nil {
		logger.SugarLogger.Errorf("failed to fetch channel %s: %v", i.ChannelID, err)
		respondEphemeral(s, i, "Something went wrong looking up this channel. Try again in a minute.")
		return false
	}
	if channel.IsThread() {
		respondEphemeral(s, i, "Threads can't be connected. Run this in the parent channel instead.")
		return false
	}
	if channel.Type != discordgo.ChannelTypeGuildText && channel.Type != discordgo.ChannelTypeGuildNews {
		respondEphemeral(s, i, "Only regular text and announcement channels can be connected.")
		return false
	}
	if missing := service.MissingPermissionNames(i.AppPermissions); len(missing) > 0 {
		respondEphemeral(s, i, "Embassy is missing these permissions in this channel: **"+strings.Join(missing, ", ")+"**.")
		return false
	}
	return true
}

func labelFromOption(sub *discordgo.ApplicationCommandInteractionDataOption, fallback string) string {
	fallback = sanitizeLabel(fallback, "External")
	if opt := sub.GetOption("label"); opt != nil {
		return sanitizeLabel(opt.StringValue(), fallback)
	}
	return fallback
}

func sanitizeLabel(label, fallback string) string {
	label = strings.Join(strings.Fields(strings.NewReplacer("*", "", "_", "", "`", "", "~", "", "|", "", "(", "", ")", "").Replace(label)), " ")
	if label == "" {
		return fallback
	}
	runes := []rune(label)
	if len(runes) > maxLabelRunes {
		label = string(runes[:maxLabelRunes])
	}
	return label
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
