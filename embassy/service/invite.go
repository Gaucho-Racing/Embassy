package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gaucho-racing/embassy/embassy/config"
	"github.com/gaucho-racing/embassy/embassy/database"
	"github.com/gaucho-racing/embassy/embassy/model"
	ulid "github.com/gaucho-racing/ulid-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInviteInvalid        = errors.New("that invite code is invalid, expired, or has already been used")
	ErrChannelAlreadyLinked = errors.New("this channel is already connected to another server")
	ErrSameGuild            = errors.New("an invite can't be accepted in the server that created it")
)

// Crockford base32 without I, L, O, U so codes survive being read aloud or retyped.
const inviteAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func generateInviteCode() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	chars := make([]byte, len(raw))
	for i, b := range raw {
		chars[i] = inviteAlphabet[int(b)%len(inviteAlphabet)]
	}
	return fmt.Sprintf("EMB-%s-%s", chars[:4], chars[4:]), nil
}

func NormalizeInviteCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func CreateInvite(homeGuildID, homeChannelID, homeLabel, createdByUserID string) (model.LinkInvite, error) {
	code, err := generateInviteCode()
	if err != nil {
		return model.LinkInvite{}, err
	}
	invite := model.LinkInvite{
		ID:              ulid.Make().Prefixed("inv"),
		Code:            code,
		HomeGuildID:     homeGuildID,
		HomeChannelID:   homeChannelID,
		HomeLabel:       homeLabel,
		CreatedByUserID: createdByUserID,
		ExpiresAt:       time.Now().Add(config.InviteTTLDuration),
	}
	if err := database.DB.Create(&invite).Error; err != nil {
		return model.LinkInvite{}, err
	}
	return invite, nil
}

// RedeemInvite atomically consumes the invite and creates the link. The row
// lock on the invite stops two concurrent accepts from both succeeding, and
// the unique index on remote_channel_id backs up the already-linked check.
func RedeemInvite(code, remoteGuildID, remoteChannelID, remoteLabel, acceptedByUserID string) (model.Link, error) {
	var link model.Link
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var invite model.LinkInvite
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("code = ? AND redeemed_at IS NULL AND expires_at > ?", NormalizeInviteCode(code), time.Now()).
			First(&invite).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInviteInvalid
		}
		if err != nil {
			return err
		}
		if invite.HomeGuildID == remoteGuildID {
			return ErrSameGuild
		}

		var existing int64
		if err := tx.Model(&model.Link{}).
			Where("remote_channel_id = ? OR home_channel_id = ?", remoteChannelID, remoteChannelID).
			Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return ErrChannelAlreadyLinked
		}

		link = model.Link{
			ID:               ulid.Make().Prefixed("lnk"),
			HomeGuildID:      invite.HomeGuildID,
			HomeChannelID:    invite.HomeChannelID,
			HomeLabel:        invite.HomeLabel,
			RemoteGuildID:    remoteGuildID,
			RemoteChannelID:  remoteChannelID,
			RemoteLabel:      remoteLabel,
			CreatedByUserID:  invite.CreatedByUserID,
			AcceptedByUserID: acceptedByUserID,
		}
		if err := tx.Create(&link).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrChannelAlreadyLinked
			}
			return err
		}

		now := time.Now()
		return tx.Model(&invite).Updates(map[string]interface{}{
			"redeemed_at":         &now,
			"redeemed_by_user_id": acceptedByUserID,
			"link_id":             link.ID,
		}).Error
	})
	if err != nil {
		return model.Link{}, err
	}
	if err := ReloadLinkCache(); err != nil {
		return link, err
	}
	return link, nil
}

func DeleteStaleInvites(olderThan time.Duration) error {
	return database.DB.Where("redeemed_at IS NULL AND expires_at < ?", time.Now().Add(-olderThan)).
		Delete(&model.LinkInvite{}).Error
}
