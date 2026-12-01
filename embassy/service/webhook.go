package service

import (
	"errors"
	"sync"

	"github.com/bwmarrin/discordgo"
	"github.com/gaucho-racing/embassy/embassy/database"
	"github.com/gaucho-racing/embassy/embassy/model"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
	"gorm.io/gorm"
)

const webhookName = "Embassy"

// webhookMu serialises webhook creation. Several source channels can mirror
// into the same home channel concurrently, and without this each would
// create its own webhook on a cold cache.
var webhookMu sync.Mutex

func GetOrCreateWebhook(channelID, guildID string) (model.ChannelWebhook, error) {
	webhookMu.Lock()
	defer webhookMu.Unlock()

	var cached model.ChannelWebhook
	err := database.DB.Where("channel_id = ?", channelID).First(&cached).Error
	if err == nil {
		return cached, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ChannelWebhook{}, err
	}

	hook, err := findOwnWebhook(channelID)
	if err != nil {
		return model.ChannelWebhook{}, err
	}
	if hook == nil {
		hook, err = Discord.WebhookCreate(channelID, webhookName, "")
		if err != nil {
			return model.ChannelWebhook{}, err
		}
		logger.SugarLogger.Infof("created webhook %s in channel %s", hook.ID, channelID)
	}

	record := model.ChannelWebhook{
		ChannelID:    channelID,
		GuildID:      guildID,
		WebhookID:    hook.ID,
		WebhookToken: hook.Token,
	}
	if err := database.DB.Save(&record).Error; err != nil {
		return model.ChannelWebhook{}, err
	}
	return record, nil
}

func findOwnWebhook(channelID string) (*discordgo.Webhook, error) {
	hooks, err := Discord.ChannelWebhooks(channelID)
	if err != nil {
		return nil, err
	}
	for _, hook := range hooks {
		if hook.ApplicationID == Discord.State.User.ID && hook.Token != "" {
			return hook, nil
		}
	}
	return nil, nil
}

func InvalidateWebhook(channelID string) {
	if err := database.DB.Where("channel_id = ?", channelID).Delete(&model.ChannelWebhook{}).Error; err != nil {
		logger.SugarLogger.Errorf("failed to invalidate webhook for %s: %v", channelID, err)
	}
}

// withWebhook runs fn against the channel's webhook, recreating it once if
// Discord reports it unknown (e.g. a server admin deleted it).
func withWebhook(channelID, guildID string, fn func(hook model.ChannelWebhook) error) error {
	hook, err := GetOrCreateWebhook(channelID, guildID)
	if err != nil {
		return err
	}
	err = fn(hook)
	if restErrorCode(err) != discordgo.ErrCodeUnknownWebhook {
		return err
	}
	logger.SugarLogger.Warnf("webhook %s for channel %s is gone, recreating", hook.WebhookID, channelID)
	InvalidateWebhook(channelID)
	hook, err = GetOrCreateWebhook(channelID, guildID)
	if err != nil {
		return err
	}
	return fn(hook)
}
