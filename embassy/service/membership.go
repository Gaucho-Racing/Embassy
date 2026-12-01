package service

import (
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
)

const membershipTTL = 10 * time.Minute

type membershipEntry struct {
	member    bool
	expiresAt time.Time
}

// membershipCache remembers whether a user belongs to a guild. The bot runs
// without the privileged Server Members intent, so the state cache only knows
// members it has seen speak; everyone else needs a REST lookup.
var membershipCache = struct {
	sync.Mutex
	entries map[string]membershipEntry
}{entries: map[string]membershipEntry{}}

func IsGuildMember(guildID, userID string) bool {
	if _, err := Discord.State.Member(guildID, userID); err == nil {
		return true
	}

	key := guildID + ":" + userID
	membershipCache.Lock()
	entry, ok := membershipCache.entries[key]
	membershipCache.Unlock()
	if ok && time.Now().Before(entry.expiresAt) {
		return entry.member
	}

	_, err := Discord.GuildMember(guildID, userID)
	switch {
	case err == nil:
		storeMembership(key, true)
		return true
	case restErrorCode(err) == discordgo.ErrCodeUnknownMember || restErrorCode(err) == discordgo.ErrCodeUnknownUser:
		storeMembership(key, false)
		return false
	default:
		logger.SugarLogger.Warnf("failed to check membership of %s in %s, not pinging: %v", userID, guildID, err)
		return false
	}
}

func storeMembership(key string, member bool) {
	membershipCache.Lock()
	defer membershipCache.Unlock()
	now := time.Now()
	for k, e := range membershipCache.entries {
		if now.After(e.expiresAt) {
			delete(membershipCache.entries, k)
		}
	}
	membershipCache.entries[key] = membershipEntry{member: member, expiresAt: now.Add(membershipTTL)}
}
