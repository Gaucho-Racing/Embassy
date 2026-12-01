package model

import "time"

type LinkInvite struct {
	ID               string     `json:"id" gorm:"primaryKey"`
	Code             string     `json:"code" gorm:"uniqueIndex"`
	GuildID          string     `json:"guild_id" gorm:"index"`
	ChannelID        string     `json:"channel_id" gorm:"index"`
	Label            string     `json:"label"`
	CreatedByUserID  string     `json:"created_by_user_id"`
	ExpiresAt        time.Time  `json:"expires_at" gorm:"index"`
	RedeemedAt       *time.Time `json:"redeemed_at"`
	RedeemedByUserID string     `json:"redeemed_by_user_id"`
	LinkID           string     `json:"link_id"`
	CreatedAt        time.Time  `json:"created_at" gorm:"autoCreateTime"`
}

func (LinkInvite) TableName() string {
	return "embassy_link_invite"
}
