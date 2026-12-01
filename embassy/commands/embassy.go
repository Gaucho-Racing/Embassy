package commands

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/gaucho-racing/embassy/embassy/config"
	"github.com/gaucho-racing/embassy/embassy/model"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
	"github.com/gaucho-racing/embassy/embassy/service"
)

const embassyCommandName = "embassy"

const maxLabelRunes = 40

var manageChannels int64 = discordgo.PermissionManageChannels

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
					{
						Type:        discordgo.ApplicationCommandOptionString,
						Name:        "label",
						Description: "Name shown next to our messages on their side",
						MaxLength:   maxLabelRunes,
					},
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
					{
						Type:        discordgo.ApplicationCommandOptionString,
						Name:        "label",
						Description: "Name shown next to your messages on their side (defaults to this server's name)",
						MaxLength:   maxLabelRunes,
					},
				},
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "status",
				Description: "Show which servers this channel is connected to",
			},
			{
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Name:        "unlink",
				Description: "Disconnect this channel from another server",
				Options: []*discordgo.ApplicationCommandOption{
					{
						Type:        discordgo.ApplicationCommandOptionString,
						Name:        "link",
						Description: "Link ID from /embassy status (only needed when several servers are connected)",
					},
				},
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
	if i.GuildID != config.DiscordHomeGuild {
		respondEphemeral(s, i, "Invites can only be created from the home server. To connect to it, use `/embassy accept` with a code you were given.")
		return
	}
	if !requireBridgeableChannel(s, i) {
		return
	}
	label := config.HomeLabel
	if opt := sub.GetOption("label"); opt != nil {
		label = sanitizeLabel(opt.StringValue(), label)
	}
	invite, err := service.CreateInvite(i.GuildID, i.ChannelID, label, interactionUserID(i))
	if err != nil {
		logger.SugarLogger.Errorf("failed to create invite: %v", err)
		respondEphemeral(s, i, "Something went wrong creating the invite. Try again in a minute.")
		return
	}
	respondEphemeral(s, i, fmt.Sprintf(
		"Invite code: `%s` (single use, expires <t:%d:R>)\n\nSend it to an admin in the other server. Once Embassy is added there, they run `/embassy accept code:%s` in the channel they want to connect. Messages from this channel will be labeled **%s** on their side.",
		invite.Code, invite.ExpiresAt.Unix(), invite.Code, label,
	))
}

func Accept(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	if i.GuildID == config.DiscordHomeGuild {
		respondEphemeral(s, i, "Invites are accepted from the other server, not the home server.")
		return
	}
	if !requireBridgeableChannel(s, i) {
		return
	}
	code := sub.GetOption("code").StringValue()
	label := service.GetGuildName(i.GuildID)
	if opt := sub.GetOption("label"); opt != nil {
		label = sanitizeLabel(opt.StringValue(), label)
	}
	label = sanitizeLabel(label, "External")

	link, err := service.RedeemInvite(code, i.GuildID, i.ChannelID, label, interactionUserID(i))
	switch {
	case errors.Is(err, service.ErrInviteInvalid), errors.Is(err, service.ErrChannelAlreadyLinked), errors.Is(err, service.ErrSameGuild):
		respondEphemeral(s, i, capitalize(err.Error())+".")
		return
	case err != nil:
		logger.SugarLogger.Errorf("failed to redeem invite: %v", err)
		respondEphemeral(s, i, "Something went wrong accepting the invite. Try again in a minute.")
		return
	}
	respondEphemeral(s, i, fmt.Sprintf("Connected to **%s**.", link.HomeLabel))
	service.AnnounceLink(link)
}

func Status(s *discordgo.Session, i *discordgo.InteractionCreate) {
	links := service.LinksForChannel(i.ChannelID)
	if len(links) == 0 {
		respondEphemeral(s, i, "This channel isn't connected to any other server.")
		return
	}
	var sb strings.Builder
	sb.WriteString("This channel is connected to:\n")
	for _, link := range links {
		_, _, _, targetLabel := service.LinkCounterpart(link, i.ChannelID)
		sb.WriteString(fmt.Sprintf("- **%s** since <t:%d:D> (`%s`)\n", targetLabel, link.CreatedAt.Unix(), link.ID))
	}
	respondEphemeral(s, i, sb.String())
}

func Unlink(s *discordgo.Session, i *discordgo.InteractionCreate, sub *discordgo.ApplicationCommandInteractionDataOption) {
	links := service.LinksForChannel(i.ChannelID)
	if len(links) == 0 {
		respondEphemeral(s, i, "This channel isn't connected to any other server.")
		return
	}
	var target *model.Link
	if opt := sub.GetOption("link"); opt != nil {
		id := strings.TrimSpace(opt.StringValue())
		for idx := range links {
			if links[idx].ID == id {
				target = &links[idx]
			}
		}
		if target == nil {
			respondEphemeral(s, i, "That link isn't connected to this channel. Run `/embassy status` to see link IDs.")
			return
		}
	} else if len(links) == 1 {
		target = &links[0]
	} else {
		respondEphemeral(s, i, "This channel is connected to several servers. Run `/embassy status` and pass the `link` you want to remove.")
		return
	}

	if err := service.Unlink(*target, "disconnected by an admin"); err != nil {
		logger.SugarLogger.Errorf("failed to unlink %s: %v", target.ID, err)
		respondEphemeral(s, i, "Something went wrong disconnecting. Try again in a minute.")
		return
	}
	_, _, _, targetLabel := service.LinkCounterpart(*target, i.ChannelID)
	respondEphemeral(s, i, fmt.Sprintf("Disconnected from **%s**.", targetLabel))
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

func sanitizeLabel(label, fallback string) string {
	label = strings.Join(strings.Fields(strings.NewReplacer("*", "", "_", "", "`", "", "~", "", "|", "").Replace(label)), " ")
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
