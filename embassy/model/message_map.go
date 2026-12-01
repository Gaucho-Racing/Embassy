package model

import "time"

// MessageMap records one mirrored copy of a source message. A source message
// longer than Discord's content limit is mirrored as several chunks, each with
// its own row ordered by Part.
type MessageMap struct {
	ID              string    `json:"id" gorm:"primaryKey"`
	LinkID          string    `json:"link_id" gorm:"index"`
	SourceChannelID string    `json:"source_channel_id"`
	SourceMessageID string    `json:"source_message_id" gorm:"index"`
	TargetChannelID string    `json:"target_channel_id"`
	TargetMessageID string    `json:"target_message_id" gorm:"index"`
	Part            int       `json:"part"`
	CreatedAt       time.Time `json:"created_at" gorm:"autoCreateTime;index"`
}

func (MessageMap) TableName() string {
	return "embassy_message_map"
}
