package model

import "time"

type LinkInvite struct {
	ID               string     `json:"id" gorm:"primaryKey"`
	Code             string     `json:"code" gorm:"uniqueIndex"`
	HomeGuildID      string     `json:"home_guild_id" gorm:"index"`
	HomeChannelID    string     `json:"home_channel_id" gorm:"index"`
	HomeLabel        string     `json:"home_label"`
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
