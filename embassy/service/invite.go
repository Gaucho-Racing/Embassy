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
)

var (
	ErrInviteInvalid        = errors.New("that invite code is invalid, expired, or has already been used")
	ErrChannelAlreadyLinked = errors.New("this channel is already connected to another server")
	ErrInviterAlreadyLinked = errors.New("the channel that created this invite has since been connected elsewhere")
	ErrSameGuild            = errors.New("an invite can't be accepted in the server that created it")
)

// Crockford base32 without I, L, O, U so codes survive being read aloud or retyped.
const inviteAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// redeemLockKey is a fixed Postgres advisory lock key. Holding it serialises
// every redemption, which is what makes "a channel is in at most one link"
// hold across both link columns; per-column unique indexes alone can't stop
// a channel appearing as side A in one link and side B in another.
const redeemLockKey = 0x656d6261737379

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

func CreateInvite(guildID, channelID, label, createdByUserID string) (model.LinkInvite, error) {
	if IsChannelLinked(channelID) {
		return model.LinkInvite{}, ErrChannelAlreadyLinked
	}
	code, err := generateInviteCode()
	if err != nil {
		return model.LinkInvite{}, err
	}
	invite := model.LinkInvite{
		ID:              ulid.Make().Prefixed("inv"),
		Code:            code,
		GuildID:         guildID,
		ChannelID:       channelID,
		Label:           label,
		CreatedByUserID: createdByUserID,
		ExpiresAt:       time.Now().Add(config.InviteTTLDuration),
	}
	if err := database.DB.Create(&invite).Error; err != nil {
		return model.LinkInvite{}, err
	}
	return invite, nil
}

// RedeemInvite atomically consumes the invite and creates the link, with the
// inviting channel as side A and the accepting channel as side B.
func RedeemInvite(code, guildID, channelID, label, acceptedByUserID string) (model.Link, error) {
	var link model.Link
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", redeemLockKey).Error; err != nil {
			return err
		}

		var invite model.LinkInvite
		err := tx.Where("code = ? AND redeemed_at IS NULL AND expires_at > ?", NormalizeInviteCode(code), time.Now()).
			First(&invite).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInviteInvalid
		}
		if err != nil {
			return err
		}
		if invite.GuildID == guildID {
			return ErrSameGuild
		}
		if linked, err := channelLinked(tx, channelID); err != nil {
			return err
		} else if linked {
			return ErrChannelAlreadyLinked
		}
		if linked, err := channelLinked(tx, invite.ChannelID); err != nil {
			return err
		} else if linked {
			return ErrInviterAlreadyLinked
		}

		link = model.Link{
			ID:               ulid.Make().Prefixed("lnk"),
			GuildAID:         invite.GuildID,
			ChannelAID:       invite.ChannelID,
			LabelA:           invite.Label,
			GuildBID:         guildID,
			ChannelBID:       channelID,
			LabelB:           label,
			CreatedByUserID:  invite.CreatedByUserID,
			AcceptedByUserID: acceptedByUserID,
		}
		if err := tx.Create(&link).Error; err != nil {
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
