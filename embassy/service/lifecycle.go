package service

import (
	"fmt"

	"github.com/gaucho-racing/embassy/embassy/database"
	"github.com/gaucho-racing/embassy/embassy/model"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
)

func AnnounceLink(link model.Link) {
	SendNotice(link.ChannelAID, fmt.Sprintf("🔗 This channel is now connected to **%s**. Messages here are shared with them.", link.LabelB))
	SendNotice(link.ChannelBID, fmt.Sprintf("🔗 This channel is now connected to **%s**. Messages here are shared with them.", link.LabelA))
}

// Unlink removes a link and tells both sides why. Channels named in
// unreachable are skipped because the bot can no longer post there.
func Unlink(link model.Link, reason string, unreachable ...string) error {
	if err := DeleteLink(link); err != nil {
		return err
	}
	skip := map[string]bool{}
	for _, channelID := range unreachable {
		skip[channelID] = true
	}
	if !skip[link.ChannelAID] {
		SendNotice(link.ChannelAID, fmt.Sprintf("🔌 This channel is no longer connected to **%s** (%s).", link.LabelB, reason))
	}
	if !skip[link.ChannelBID] {
		SendNotice(link.ChannelBID, fmt.Sprintf("🔌 This channel is no longer connected to **%s** (%s).", link.LabelA, reason))
	}
	logger.SugarLogger.Infof("unlinked %s (%s <-> %s): %s", link.ID, link.ChannelAID, link.ChannelBID, reason)
	return nil
}

func HandleChannelDeleted(channelID string) {
	if link, ok := LinkForChannel(channelID); ok {
		if err := Unlink(link, "the connected channel was deleted", channelID); err != nil {
			logger.SugarLogger.Errorf("failed to unlink %s after channel delete: %v", link.ID, err)
		}
	}
	InvalidateWebhook(channelID)
}

func HandleGuildRemoved(guildID string) {
	links, err := LinksForGuild(guildID)
	if err != nil {
		logger.SugarLogger.Errorf("failed to load links for removed guild %s: %v", guildID, err)
		return
	}
	for _, link := range links {
		unreachable := link.ChannelAID
		if link.GuildBID == guildID {
			unreachable = link.ChannelBID
		}
		if err := Unlink(link, "Embassy was removed from their server", unreachable); err != nil {
			logger.SugarLogger.Errorf("failed to unlink %s after guild removal: %v", link.ID, err)
		}
	}
	if err := database.DB.Where("guild_id = ?", guildID).Delete(&model.ChannelWebhook{}).Error; err != nil {
		logger.SugarLogger.Errorf("failed to clear webhooks for guild %s: %v", guildID, err)
	}
}
