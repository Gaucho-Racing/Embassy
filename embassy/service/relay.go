package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/gaucho-racing/embassy/embassy/config"
	"github.com/gaucho-racing/embassy/embassy/model"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
)

// Discord caps a whole multipart request at 25 MiB regardless of the
// per-attachment limit, so attachments are packed under this budget.
const maxRequestBytes = 24 * 1024 * 1024

var attachmentClient = &http.Client{Timeout: 60 * time.Second}

// relayQueues gives each source channel a single worker so creates, edits,
// and deletes are mirrored in the order they happened. discordgo dispatches
// gateway events on separate goroutines, so without this an edit could race
// ahead of the create it modifies.
var relayQueues = struct {
	sync.Mutex
	byChannel map[string]chan func()
}{byChannel: map[string]chan func(){}}

func enqueue(channelID string, job func()) {
	relayQueues.Lock()
	queue, ok := relayQueues.byChannel[channelID]
	if !ok {
		queue = make(chan func(), 256)
		relayQueues.byChannel[channelID] = queue
		go func() {
			for job := range queue {
				runJob(channelID, job)
			}
		}()
	}
	relayQueues.Unlock()
	queue <- job
}

func runJob(channelID string, job func()) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugarLogger.Errorf("relay job for channel %s panicked: %v", channelID, r)
		}
	}()
	job()
}

func shouldRelay(m *discordgo.Message) bool {
	if m.Author == nil || m.Author.Bot || m.WebhookID != "" {
		return false
	}
	return m.Type == discordgo.MessageTypeDefault || m.Type == discordgo.MessageTypeReply
}

func RelayMessageCreate(m *discordgo.Message) {
	link, ok := LinkForChannel(m.ChannelID)
	if !ok || !shouldRelay(m) {
		return
	}
	enqueue(m.ChannelID, func() { relayCreate(m, link) })
}

func RelayMessageUpdate(m *discordgo.Message) {
	if m.EditedTimestamp == nil || !IsChannelLinked(m.ChannelID) {
		return
	}
	if m.Author != nil && (m.Author.Bot || m.WebhookID != "") {
		return
	}
	enqueue(m.ChannelID, func() { relayUpdate(m) })
}

func RelayMessageDelete(channelID, messageID string) {
	if !IsChannelLinked(channelID) {
		return
	}
	enqueue(channelID, func() { relayDelete(messageID) })
}

type downloadedAttachment struct {
	name        string
	contentType string
	data        []byte
}

func relayCreate(m *discordgo.Message, link model.Link) {
	files, skippedNotes := downloadAttachments(m.Attachments)
	source, target := link.Sides(m.ChannelID)
	body, pingUserIDs := RewriteMentions(m, target.GuildID)
	chunks := ChunkContent(composeContent(m, link, target, body, skippedNotes))
	if len(chunks) == 0 && len(files) == 0 {
		return
	}
	if len(chunks) == 0 {
		chunks = []string{""}
	}

	username := WebhookUsername(AuthorDisplayName(m), source.Label)
	avatar := AuthorAvatarURL(m)
	for part, chunk := range chunks {
		params := &discordgo.WebhookParams{
			Content:         chunk,
			Username:        username,
			AvatarURL:       avatar,
			AllowedMentions: allowedUserMentions(pingUserIDs),
		}
		if part == len(chunks)-1 {
			params.Files = toDiscordFiles(files)
		}
		var sent *discordgo.Message
		err := withWebhook(target.ChannelID, target.GuildID, func(hook model.ChannelWebhook) error {
			var execErr error
			sent, execErr = Discord.WebhookExecute(hook.WebhookID, hook.WebhookToken, true, params)
			return execErr
		})
		if err != nil {
			logger.SugarLogger.Errorf("link %s: failed to mirror message %s into %s: %v", link.ID, m.ID, target.ChannelID, err)
			return
		}
		if err := CreateMessageMap(model.MessageMap{
			LinkID:          link.ID,
			SourceChannelID: m.ChannelID,
			SourceMessageID: m.ID,
			TargetChannelID: target.ChannelID,
			TargetMessageID: sent.ID,
			Part:            part,
		}); err != nil {
			logger.SugarLogger.Errorf("link %s: failed to record mapping for %s: %v", link.ID, m.ID, err)
		}
	}
}

func relayUpdate(m *discordgo.Message) {
	mappings, err := GetMessageMapsBySource(m.ID)
	if err != nil {
		logger.SugarLogger.Errorf("failed to load mappings for edited message %s: %v", m.ID, err)
		return
	}
	if len(mappings) == 0 {
		return
	}
	link, err := GetLinkByID(mappings[0].LinkID)
	if err != nil {
		return
	}
	if m.GuildID == "" {
		if channel, err := GetChannel(m.ChannelID); err == nil {
			m.GuildID = channel.GuildID
		}
	}
	_, target := link.Sides(m.ChannelID)
	body, pingUserIDs := RewriteMentions(m, target.GuildID)
	chunks := ChunkContent(composeContent(m, link, target, body, attachmentNotesOnly(m.Attachments)))

	for i, mapping := range mappings {
		if i >= len(chunks) {
			deleteMirror(target, mapping)
			continue
		}
		content := chunks[i]
		err := withWebhook(target.ChannelID, target.GuildID, func(hook model.ChannelWebhook) error {
			_, editErr := Discord.WebhookMessageEdit(hook.WebhookID, hook.WebhookToken, mapping.TargetMessageID, &discordgo.WebhookEdit{
				Content:         &content,
				AllowedMentions: allowedUserMentions(pingUserIDs),
			})
			return editErr
		})
		if err != nil {
			logger.SugarLogger.Errorf("link %s: failed to edit mirror %s: %v", link.ID, mapping.TargetMessageID, err)
		}
	}
	if len(chunks) > len(mappings) {
		logger.SugarLogger.Warnf("link %s: edit of %s grew past %d chunks, extra content not mirrored", link.ID, m.ID, len(mappings))
	}
}

func relayDelete(messageID string) {
	mappings, err := GetMessageMapsBySource(messageID)
	if err != nil {
		logger.SugarLogger.Errorf("failed to load mappings for deleted message %s: %v", messageID, err)
		return
	}
	if len(mappings) > 0 {
		if link, err := GetLinkByID(mappings[0].LinkID); err == nil {
			_, target := link.Sides(mappings[0].SourceChannelID)
			for _, mapping := range mappings {
				deleteMirror(target, mapping)
			}
		}
	}
	if err := DeleteMessageMapsByTarget(messageID); err != nil {
		logger.SugarLogger.Errorf("failed to clear mappings targeting %s: %v", messageID, err)
	}
}

func deleteMirror(target model.LinkSide, mapping model.MessageMap) {
	err := withWebhook(target.ChannelID, target.GuildID, func(hook model.ChannelWebhook) error {
		return Discord.WebhookMessageDelete(hook.WebhookID, hook.WebhookToken, mapping.TargetMessageID)
	})
	if err != nil && restErrorCode(err) != discordgo.ErrCodeUnknownMessage {
		logger.SugarLogger.Errorf("failed to delete mirror %s: %v", mapping.TargetMessageID, err)
		return
	}
	if err := DeleteMessageMap(mapping.ID); err != nil {
		logger.SugarLogger.Errorf("failed to delete mapping %s: %v", mapping.ID, err)
	}
}

func composeContent(m *discordgo.Message, link model.Link, target model.LinkSide, body string, notes []string) string {
	var sb strings.Builder
	if prefix := replyPrefix(m, link, target); prefix != "" {
		sb.WriteString(prefix)
		sb.WriteString("\n")
	}
	sb.WriteString(body)
	for _, sticker := range m.StickerItems {
		sb.WriteString("\n-# sent a sticker: ")
		sb.WriteString(sticker.Name)
	}
	for _, note := range notes {
		sb.WriteString("\n")
		sb.WriteString(note)
	}
	return strings.TrimSpace(sb.String())
}

// replyPrefix renders a reply as a subtext line linking to the mirrored
// parent. Webhooks can't send real replies, so this is the closest analogue.
func replyPrefix(m *discordgo.Message, link model.Link, target model.LinkSide) string {
	if m.MessageReference == nil || m.Type != discordgo.MessageTypeReply {
		return ""
	}
	referenced := m.ReferencedMessage
	if referenced == nil {
		fetched, err := Discord.ChannelMessage(m.ChannelID, m.MessageReference.MessageID)
		if err == nil {
			referenced = fetched
		}
	}
	name := "a message"
	if referenced != nil && referenced.Author != nil {
		name = referenced.Author.Username
		if referenced.WebhookID == "" {
			name = AuthorDisplayName(referenced)
		}
	}
	targetMessageID, ok := FindCounterpartMessage(link.ID, m.MessageReference.MessageID)
	if !ok {
		return fmt.Sprintf("-# ↪ replying to %s", name)
	}
	return fmt.Sprintf("-# ↪ replying to [%s](%s)", name, JumpURL(target.GuildID, target.ChannelID, targetMessageID))
}

func downloadAttachments(attachments []*discordgo.MessageAttachment) ([]downloadedAttachment, []string) {
	files := []downloadedAttachment{}
	notes := []string{}
	var budget int64 = maxRequestBytes
	for _, attachment := range attachments {
		size := int64(attachment.Size)
		if size > config.MaxAttachmentBytesLimit || size > budget {
			notes = append(notes, oversizedNote(attachment))
			continue
		}
		data, err := fetchAttachment(attachment.URL)
		if err != nil {
			logger.SugarLogger.Errorf("failed to download attachment %s: %v", attachment.ID, err)
			notes = append(notes, fmt.Sprintf("-# 📎 %s (failed to mirror)", attachment.Filename))
			continue
		}
		budget -= int64(len(data))
		files = append(files, downloadedAttachment{name: attachment.Filename, contentType: attachment.ContentType, data: data})
	}
	return files, notes
}

// attachmentNotesOnly reproduces the notes an attachment set produced at
// create time without re-downloading anything, so edits keep the same text.
func attachmentNotesOnly(attachments []*discordgo.MessageAttachment) []string {
	notes := []string{}
	var budget int64 = maxRequestBytes
	for _, attachment := range attachments {
		size := int64(attachment.Size)
		if size > config.MaxAttachmentBytesLimit || size > budget {
			notes = append(notes, oversizedNote(attachment))
			continue
		}
		budget -= size
	}
	return notes
}

func oversizedNote(attachment *discordgo.MessageAttachment) string {
	return fmt.Sprintf("-# 📎 [%s](%s) (too large to mirror, link expires)", attachment.Filename, attachment.URL)
}

func fetchAttachment(url string) ([]byte, error) {
	resp, err := attachmentClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, config.MaxAttachmentBytesLimit+1))
}

func toDiscordFiles(files []downloadedAttachment) []*discordgo.File {
	result := make([]*discordgo.File, 0, len(files))
	for _, f := range files {
		result = append(result, &discordgo.File{Name: f.name, ContentType: f.contentType, Reader: bytes.NewReader(f.data)})
	}
	return result
}
