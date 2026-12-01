package service

import (
	"sync"

	"github.com/gaucho-racing/embassy/embassy/database"
	"github.com/gaucho-racing/embassy/embassy/model"
	"gorm.io/gorm"
)

// linkCache indexes every link by both of its channel IDs. Every message the
// bot sees is checked against it, so it avoids a database hit per message.
// It assumes a single replica; with several, a link change on one replica
// would not be seen by the others until restart.
var linkCache = struct {
	sync.RWMutex
	byChannel map[string][]model.Link
}{byChannel: map[string][]model.Link{}}

func ReloadLinkCache() error {
	links := []model.Link{}
	if err := database.DB.Find(&links).Error; err != nil {
		return err
	}
	byChannel := make(map[string][]model.Link, len(links)*2)
	for _, link := range links {
		byChannel[link.HomeChannelID] = append(byChannel[link.HomeChannelID], link)
		byChannel[link.RemoteChannelID] = append(byChannel[link.RemoteChannelID], link)
	}
	linkCache.Lock()
	linkCache.byChannel = byChannel
	linkCache.Unlock()
	return nil
}

func LinksForChannel(channelID string) []model.Link {
	linkCache.RLock()
	defer linkCache.RUnlock()
	links := linkCache.byChannel[channelID]
	result := make([]model.Link, len(links))
	copy(result, links)
	return result
}

func LinksForGuild(guildID string) ([]model.Link, error) {
	links := []model.Link{}
	err := database.DB.Where("home_guild_id = ? OR remote_guild_id = ?", guildID, guildID).Find(&links).Error
	return links, err
}

func GetLinkByID(id string) (model.Link, error) {
	var link model.Link
	if err := database.DB.Where("id = ?", id).First(&link).Error; err != nil {
		return model.Link{}, err
	}
	return link, nil
}

// DeleteLink removes the link along with its message mappings, since mirrored
// messages can no longer be edited or deleted through a link that is gone.
func DeleteLink(link model.Link) error {
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("link_id = ?", link.ID).Delete(&model.MessageMap{}).Error; err != nil {
			return err
		}
		return tx.Delete(&link).Error
	})
	if err != nil {
		return err
	}
	return ReloadLinkCache()
}

func IsChannelLinked(channelID string) bool {
	return len(LinksForChannel(channelID)) > 0
}

func IsRemoteChannel(channelID string) bool {
	for _, link := range LinksForChannel(channelID) {
		if link.RemoteChannelID == channelID {
			return true
		}
	}
	return false
}

// LinkCounterpart returns the channel on the other side of the link from
// channelID, along with the label shown on messages originating from
// channelID and the guild of the counterpart.
func LinkCounterpart(link model.Link, channelID string) (targetChannelID, targetGuildID, sourceLabel, targetLabel string) {
	if link.HomeChannelID == channelID {
		return link.RemoteChannelID, link.RemoteGuildID, link.HomeLabel, link.RemoteLabel
	}
	return link.HomeChannelID, link.HomeGuildID, link.RemoteLabel, link.HomeLabel
}
