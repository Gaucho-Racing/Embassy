package service

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
)

const (
	maxContentRunes  = 2000
	maxUsernameRunes = 80
)

var (
	userMentionPattern    = regexp.MustCompile(`<@!?(\d+)>`)
	roleMentionPattern    = regexp.MustCompile(`<@&(\d+)>`)
	channelMentionPattern = regexp.MustCompile(`<#(\d+)>`)
	forbiddenNamePattern  = regexp.MustCompile(`(?i)discord|clyde`)
)

func AuthorDisplayName(m *discordgo.Message) string {
	if m.Member != nil && m.Member.Nick != "" {
		return m.Member.Nick
	}
	return m.Author.DisplayName()
}

// AuthorAvatarURL prefers the per-server avatar. The member attached to a
// MESSAGE_CREATE has no nested user, so Member.AvatarURL can't be used here.
func AuthorAvatarURL(m *discordgo.Message) string {
	if m.Member != nil && m.Member.Avatar != "" && m.GuildID != "" {
		return discordgo.EndpointGuildMemberAvatar(m.GuildID, m.Author.ID, m.Member.Avatar)
	}
	return m.Author.AvatarURL("256")
}

// WebhookUsername builds "Name · Label" within Discord's webhook username
// rules: at most 80 characters and no "discord" or "clyde" substrings.
func WebhookUsername(name, label string) string {
	suffix := " · " + label
	name = forbiddenNamePattern.ReplaceAllStringFunc(name, defang)
	suffix = forbiddenNamePattern.ReplaceAllStringFunc(suffix, defang)
	room := maxUsernameRunes - utf8.RuneCountInString(suffix)
	if room < 1 {
		return truncateRunes(name+suffix, maxUsernameRunes)
	}
	return truncateRunes(name, room) + suffix
}

func defang(word string) string {
	runes := []rune(word)
	for i, r := range runes {
		switch r {
		case 'o', 'O':
			runes[i] = '0'
			return string(runes)
		case 'l', 'L':
			runes[i] = '1'
			return string(runes)
		}
	}
	return string(runes)
}

// RewriteMentions turns user, role, and channel mentions into plain text,
// because their IDs only resolve in the server they came from.
func RewriteMentions(m *discordgo.Message) string {
	mentioned := make(map[string]*discordgo.User, len(m.Mentions))
	for _, u := range m.Mentions {
		mentioned[u.ID] = u
	}
	content := userMentionPattern.ReplaceAllStringFunc(m.Content, func(match string) string {
		id := userMentionPattern.FindStringSubmatch(match)[1]
		if member, err := Discord.State.Member(m.GuildID, id); err == nil && member.Nick != "" {
			return "@" + member.Nick
		}
		if u, ok := mentioned[id]; ok {
			return "@" + u.DisplayName()
		}
		return "@unknown-user"
	})
	content = roleMentionPattern.ReplaceAllStringFunc(content, func(match string) string {
		id := roleMentionPattern.FindStringSubmatch(match)[1]
		if role, err := Discord.State.Role(m.GuildID, id); err == nil {
			return "@" + role.Name
		}
		return "@unknown-role"
	})
	content = channelMentionPattern.ReplaceAllStringFunc(content, func(match string) string {
		id := channelMentionPattern.FindStringSubmatch(match)[1]
		if channel, err := GetChannel(id); err == nil {
			return "#" + channel.Name
		}
		return "#unknown-channel"
	})
	return content
}

// ChunkContent splits content into pieces Discord will accept, preferring to
// break on newlines, then spaces, before falling back to a hard cut.
func ChunkContent(content string) []string {
	if content == "" {
		return nil
	}
	chunks := []string{}
	runes := []rune(content)
	for len(runes) > maxContentRunes {
		window := string(runes[:maxContentRunes])
		cut := strings.LastIndex(window, "\n")
		if cut <= 0 {
			cut = strings.LastIndex(window, " ")
		}
		if cut <= 0 {
			chunks = append(chunks, window)
			runes = runes[maxContentRunes:]
			continue
		}
		piece := window[:cut]
		chunks = append(chunks, piece)
		runes = runes[utf8.RuneCountInString(piece)+1:]
	}
	if len(runes) > 0 {
		chunks = append(chunks, string(runes))
	}
	return chunks
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func noMentions() *discordgo.MessageAllowedMentions {
	return &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}}
}
