package model

import "time"

type ChannelWebhook struct {
	ChannelID    string    `json:"channel_id" gorm:"primaryKey"`
	GuildID      string    `json:"guild_id" gorm:"index"`
	WebhookID    string    `json:"webhook_id" gorm:"uniqueIndex"`
	WebhookToken string    `json:"-"`
	CreatedAt    time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (ChannelWebhook) TableName() string {
	return "embassy_channel_webhook"
}
