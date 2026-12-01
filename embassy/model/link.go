package model

import "time"

// Link pairs two channels in different guilds. Neither side is privileged:
// side A created the invite and side B accepted it, but both mirror into
// each other identically. Each side carries the label shown next to its
// authors' names on the other side. A channel belongs to at most one link.
type Link struct {
	ID               string    `json:"id" gorm:"primaryKey"`
	GuildAID         string    `json:"guild_a_id" gorm:"index"`
	ChannelAID       string    `json:"channel_a_id" gorm:"uniqueIndex"`
	LabelA           string    `json:"label_a"`
	GuildBID         string    `json:"guild_b_id" gorm:"index"`
	ChannelBID       string    `json:"channel_b_id" gorm:"uniqueIndex"`
	LabelB           string    `json:"label_b"`
	CreatedByUserID  string    `json:"created_by_user_id"`
	AcceptedByUserID string    `json:"accepted_by_user_id"`
	CreatedAt        time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt        time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (Link) TableName() string {
	return "embassy_link"
}

// LinkSide is one end of a link as seen from a given channel.
type LinkSide struct {
	GuildID   string
	ChannelID string
	Label     string
}

// Sides returns the side containing channelID and the opposite side.
func (l Link) Sides(channelID string) (self LinkSide, other LinkSide) {
	a := LinkSide{GuildID: l.GuildAID, ChannelID: l.ChannelAID, Label: l.LabelA}
	b := LinkSide{GuildID: l.GuildBID, ChannelID: l.ChannelBID, Label: l.LabelB}
	if channelID == l.ChannelBID {
		return b, a
	}
	return a, b
}
