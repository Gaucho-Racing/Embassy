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
	byChannel map[string]model.Link
}{byChannel: map[string]model.Link{}}

func ReloadLinkCache() error {
	links := []model.Link{}
	if err := database.DB.Find(&links).Error; err != nil {
		return err
	}
	byChannel := make(map[string]model.Link, len(links)*2)
	for _, link := range links {
		byChannel[link.ChannelAID] = link
		byChannel[link.ChannelBID] = link
	}
	linkCache.Lock()
	linkCache.byChannel = byChannel
	linkCache.Unlock()
	return nil
}

func LinkForChannel(channelID string) (model.Link, bool) {
	linkCache.RLock()
	defer linkCache.RUnlock()
	link, ok := linkCache.byChannel[channelID]
	return link, ok
}

func IsChannelLinked(channelID string) bool {
	_, ok := LinkForChannel(channelID)
	return ok
}

func LinksForGuild(guildID string) ([]model.Link, error) {
	links := []model.Link{}
	err := database.DB.Where("guild_a_id = ? OR guild_b_id = ?", guildID, guildID).Find(&links).Error
	return links, err
}

func GetLinkByID(id string) (model.Link, error) {
	var link model.Link
	if err := database.DB.Where("id = ?", id).First(&link).Error; err != nil {
		return model.Link{}, err
	}
	return link, nil
}

// SetLinkLabel updates the label for whichever side of the link channelID is on.
func SetLinkLabel(link model.Link, channelID, label string) (model.Link, error) {
	column := "label_a"
	if channelID == link.ChannelBID {
		column = "label_b"
	}
	if err := database.DB.Model(&link).Update(column, label).Error; err != nil {
		return model.Link{}, err
	}
	if err := ReloadLinkCache(); err != nil {
		return model.Link{}, err
	}
	return GetLinkByID(link.ID)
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

func channelLinked(tx *gorm.DB, channelID string) (bool, error) {
	var count int64
	err := tx.Model(&model.Link{}).
		Where("channel_a_id = ? OR channel_b_id = ?", channelID, channelID).
		Count(&count).Error
	return count > 0, err
}
