package service

import (
	"fmt"

	"github.com/gaucho-racing/embassy/embassy/database"
	"github.com/gaucho-racing/embassy/embassy/model"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
)

func AnnounceLink(link model.Link) {
	SendNotice(link.HomeChannelID, fmt.Sprintf("🔗 This channel is now connected to **%s**. Messages here are shared with them.", link.RemoteLabel))
	SendNotice(link.RemoteChannelID, fmt.Sprintf("🔗 This channel is now connected to **%s**. Messages here are shared with them.", link.HomeLabel))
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
	if !skip[link.HomeChannelID] {
		SendNotice(link.HomeChannelID, fmt.Sprintf("🔌 This channel is no longer connected to **%s** (%s).", link.RemoteLabel, reason))
	}
	if !skip[link.RemoteChannelID] {
		SendNotice(link.RemoteChannelID, fmt.Sprintf("🔌 This channel is no longer connected to **%s** (%s).", link.HomeLabel, reason))
	}
	logger.SugarLogger.Infof("unlinked %s (%s <-> %s): %s", link.ID, link.HomeChannelID, link.RemoteChannelID, reason)
	return nil
}

func HandleChannelDeleted(channelID string) {
	for _, link := range LinksForChannel(channelID) {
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
		unreachable := link.RemoteChannelID
		if link.HomeGuildID == guildID {
			unreachable = link.HomeChannelID
		}
		if err := Unlink(link, "Embassy was removed from their server", unreachable); err != nil {
			logger.SugarLogger.Errorf("failed to unlink %s after guild removal: %v", link.ID, err)
		}
	}
	if err := database.DB.Where("guild_id = ?", guildID).Delete(&model.ChannelWebhook{}).Error; err != nil {
		logger.SugarLogger.Errorf("failed to clear webhooks for guild %s: %v", guildID, err)
	}
}
