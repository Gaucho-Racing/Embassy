package service

import (
	"time"

	"github.com/gaucho-racing/embassy/embassy/config"
	"github.com/gaucho-racing/embassy/embassy/database"
	"github.com/gaucho-racing/embassy/embassy/model"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
	ulid "github.com/gaucho-racing/ulid-go"
)

func CreateMessageMap(mapping model.MessageMap) error {
	mapping.ID = ulid.Make().Prefixed("msg")
	return database.DB.Create(&mapping).Error
}

func GetMessageMapsBySource(sourceMessageID string) ([]model.MessageMap, error) {
	mappings := []model.MessageMap{}
	err := database.DB.Where("source_message_id = ?", sourceMessageID).Order("link_id, part asc").Find(&mappings).Error
	return mappings, err
}

// FindCounterpartMessage resolves a message ID in one channel of a link to
// its mirror in the other: either it is a source we mirrored, or it is itself
// a mirror whose source lives on the other side.
func FindCounterpartMessage(linkID, messageID string) (string, bool) {
	var mapping model.MessageMap
	err := database.DB.Where("link_id = ? AND source_message_id = ?", linkID, messageID).Order("part asc").First(&mapping).Error
	if err == nil {
		return mapping.TargetMessageID, true
	}
	err = database.DB.Where("link_id = ? AND target_message_id = ?", linkID, messageID).First(&mapping).Error
	if err == nil {
		return mapping.SourceMessageID, true
	}
	return "", false
}

func DeleteMessageMap(id string) error {
	return database.DB.Where("id = ?", id).Delete(&model.MessageMap{}).Error
}

func DeleteMessageMapsByTarget(targetMessageID string) error {
	return database.DB.Where("target_message_id = ?", targetMessageID).Delete(&model.MessageMap{}).Error
}

// StartMaintenanceCron prunes message mappings past retention (mirrors that
// old are no longer kept in sync) and expired invites.
func StartMaintenanceCron() {
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			runMaintenance()
			<-ticker.C
		}
	}()
}

func runMaintenance() {
	cutoff := time.Now().Add(-config.MessageMapRetentionDuration)
	result := database.DB.Where("created_at < ?", cutoff).Delete(&model.MessageMap{})
	if result.Error != nil {
		logger.SugarLogger.Errorf("failed to prune message maps: %v", result.Error)
	} else if result.RowsAffected > 0 {
		logger.SugarLogger.Infof("pruned %d message maps older than %s", result.RowsAffected, config.MessageMapRetention)
	}
	if err := DeleteStaleInvites(7 * 24 * time.Hour); err != nil {
		logger.SugarLogger.Errorf("failed to prune stale invites: %v", err)
	}
}
