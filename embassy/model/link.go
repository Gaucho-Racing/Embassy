package model

import "time"

// Link connects a channel in the home guild to a channel in a remote guild.
// A home channel may hold many links (one per customer); a remote channel
// holds at most one. Messages from home fan out to every remote, while
// messages from a remote only reach home, so customers never see each other.
type Link struct {
	ID               string    `json:"id" gorm:"primaryKey"`
	HomeGuildID      string    `json:"home_guild_id" gorm:"index"`
	HomeChannelID    string    `json:"home_channel_id" gorm:"index"`
	HomeLabel        string    `json:"home_label"`
	RemoteGuildID    string    `json:"remote_guild_id" gorm:"index"`
	RemoteChannelID  string    `json:"remote_channel_id" gorm:"uniqueIndex"`
	RemoteLabel      string    `json:"remote_label"`
	CreatedByUserID  string    `json:"created_by_user_id"`
	AcceptedByUserID string    `json:"accepted_by_user_id"`
	CreatedAt        time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt        time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (Link) TableName() string {
	return "embassy_link"
}
