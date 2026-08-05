package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

const localAttachmentUploadBodyLimit = (50 << 20) + (64 << 10)

func (s *Server) bindLocalSocialAttachments(ctx context.Context, accountUserID, messageKind, targetID, messageID string, attachmentIDs []string) ([]domain.SocialAttachment, error) {
	if len(attachmentIDs) == 0 {
		return []domain.SocialAttachment{}, nil
	}
	attachmentStore, ok := s.store.(store.SocialAttachmentStore)
	if !ok {
		return nil, errors.New("本机附件存储不可用")
	}
	return attachmentStore.BindSocialAttachments(ctx, accountUserID, messageKind, targetID, messageID, attachmentIDs)
}

func (s *Server) handleLocalSocialAttachmentUpload(w http.ResponseWriter, r *http.Request) {
	attachmentStore, ok := s.store.(store.SocialAttachmentStore)
	if !ok || s.socialAttachmentCache == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("本机附件能力暂时不可用"))
		return
	}
	accountUserID, ok := s.currentSocialAccountUserID(w)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, localAttachmentUploadBodyLimit)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("附件格式无效"))
		return
	}
	fields := map[string]string{}
	for {
		part, nextErr := reader.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			writeError(w, http.StatusBadRequest, errors.New("附件格式无效"))
			return
		}
		if part.FileName() == "" {
			value, readErr := io.ReadAll(io.LimitReader(part, 4097))
			_ = part.Close()
			if readErr != nil || len(value) > 4096 {
				writeError(w, http.StatusBadRequest, errors.New("附件字段无效"))
				return
			}
			fields[part.FormName()] = strings.TrimSpace(string(value))
			continue
		}
		if part.FormName() != "file" || fields["id"] == "" || fields["target_type"] == "" || fields["target_id"] == "" {
			_ = part.Close()
			writeError(w, http.StatusBadRequest, errors.New("附件信息不完整"))
			return
		}
		fileName := filepath.Base(part.FileName())
		cached, cacheErr := s.socialAttachmentCache.Save(r.Context(), part)
		_ = part.Close()
		if cacheErr != nil {
			writeError(w, http.StatusBadRequest, cacheErr)
			return
		}
		response, uploadErr := s.cloudNodeManager.UploadSocialAttachment(r.Context(), cloudnode.SocialAttachmentUpload{
			ID: fields["id"], TargetType: fields["target_type"], TargetID: fields["target_id"], Name: fileName, SizeBytes: cached.SizeBytes,
			Open: func() (io.ReadCloser, error) { return s.socialAttachmentCache.Open(cached.Path) },
		})
		if uploadErr != nil || response.Status < 200 || response.Status >= 300 {
			s.writeSocialProxyResponse(w, response, uploadErr)
			return
		}
		var envelope struct {
			Data struct {
				Attachment domain.SocialAttachment `json:"attachment"`
			} `json:"data"`
		}
		if json.Unmarshal(response.Body, &envelope) != nil || envelope.Data.Attachment.ID == "" || envelope.Data.Attachment.SHA256 != cached.SHA256 {
			writeError(w, http.StatusBadGateway, errors.New("云端返回的附件信息无效"))
			return
		}
		attachment := envelope.Data.Attachment
		attachment.AccountUserID = accountUserID
		attachment.MessageKind = fields["target_type"]
		attachment.TargetID = fields["target_id"]
		attachment.LocalPath = cached.Path
		attachment.Status = domain.SocialAttachmentAvailable
		attachment.UpdatedAt = time.Now().UTC()
		attachment.ContentURL = "/api/social/attachments/" + attachment.ID + "/content"
		if err := attachmentStore.UpsertSocialAttachments(r.Context(), []domain.SocialAttachment{attachment}); err != nil {
			writeError(w, http.StatusInternalServerError, errors.New("保存附件记录失败"))
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"attachment": attachment}})
		return
	}
	writeError(w, http.StatusBadRequest, errors.New("请选择要发送的文件"))
}

func (s *Server) handleLocalSocialAttachmentContent(w http.ResponseWriter, r *http.Request, attachmentID string) {
	attachmentStore, ok := s.store.(store.SocialAttachmentStore)
	if !ok || s.socialAttachmentCache == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("本机附件能力暂时不可用"))
		return
	}
	accountUserID, ok := s.currentSocialAccountUserID(w)
	if !ok {
		return
	}
	attachment, err := attachmentStore.GetSocialAttachment(r.Context(), accountUserID, attachmentID)
	if err != nil {
		writeError(w, http.StatusNotFound, errors.New("附件不存在"))
		return
	}
	manualFileDownload := attachment.Kind == "file" && (attachment.Status != domain.SocialAttachmentAvailable || attachment.LocalPath == "")
	if attachment.Status != domain.SocialAttachmentAvailable || attachment.LocalPath == "" {
		if !attachment.ExpiresAt.After(time.Now().UTC()) {
			writeError(w, http.StatusGone, errors.New("附件已过期，无法下载"))
			return
		}
		attachment, err = s.downloadSocialAttachment(r.Context(), attachment)
		if err != nil {
			writeError(w, http.StatusBadGateway, errors.New("附件下载失败，请重试"))
			return
		}
		if manualFileDownload {
			s.enqueueDownloadedSocialAttachmentForSecretary(context.Background(), attachment)
		}
	}
	content, err := s.socialAttachmentCache.Open(attachment.LocalPath)
	if err != nil {
		writeError(w, http.StatusNotFound, errors.New("附件缓存不存在"))
		return
	}
	defer content.Close()
	disposition := "attachment"
	if attachment.Kind == "image" {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", attachment.MediaType)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", attachment.SizeBytes))
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": filepath.Base(attachment.Name)}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, content)
}

func (s *Server) prepareIncomingSocialAttachments(ctx context.Context, accountUserID, messageKind, targetID, messageID string, incoming []domain.SocialAttachment) ([]domain.SocialAttachment, error) {
	attachmentStore, ok := s.store.(store.SocialAttachmentStore)
	if !ok || len(incoming) == 0 {
		return []domain.SocialAttachment{}, nil
	}
	now := time.Now().UTC()
	for index := range incoming {
		incoming[index].AccountUserID = accountUserID
		incoming[index].MessageID = messageID
		incoming[index].MessageKind = messageKind
		incoming[index].TargetID = targetID
		if incoming[index].Kind == "image" {
			incoming[index].Status = domain.SocialAttachmentDownloading
		} else {
			incoming[index].Status = domain.SocialAttachmentRemote
		}
		incoming[index].UpdatedAt = now
	}
	if err := attachmentStore.UpsertSocialAttachments(ctx, incoming); err != nil {
		return nil, err
	}
	prepared := make([]domain.SocialAttachment, 0, len(incoming))
	for _, item := range incoming {
		stored, err := attachmentStore.GetSocialAttachment(ctx, accountUserID, item.ID)
		if err != nil {
			return nil, err
		}
		prepared = append(prepared, stored)
		if stored.Kind == "image" && stored.Status != domain.SocialAttachmentAvailable {
			s.queueSocialAttachmentDownload(stored)
		}
	}
	return prepared, nil
}

func (s *Server) queueSocialAttachmentDownload(attachment domain.SocialAttachment) {
	if s.cloudNodeManager == nil || s.socialAttachmentCache == nil {
		return
	}
	key := attachment.AccountUserID + ":" + attachment.ID
	s.mu.Lock()
	if _, exists := s.attachmentDownloads[key]; exists {
		s.mu.Unlock()
		return
	}
	s.attachmentDownloads[key] = struct{}{}
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.attachmentDownloads, key)
			s.mu.Unlock()
		}()
		delays := []time.Duration{0, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, time.Minute}
		for attempt := 0; time.Now().Before(attachment.ExpiresAt); attempt++ {
			delay := delays[min(attempt, len(delays)-1)]
			if delay > 0 {
				timer := time.NewTimer(delay)
				<-timer.C
			}
			if _, err := s.downloadSocialAttachment(context.Background(), attachment); err == nil {
				return
			}
		}
		if attachmentStore, ok := s.store.(store.SocialAttachmentStore); ok {
			_ = attachmentStore.UpdateSocialAttachmentStatus(context.Background(), attachment.AccountUserID, attachment.ID, domain.SocialAttachmentFailed)
		}
		s.publishSocialAttachmentUpdate(attachment.ID)
	}()
}

func (s *Server) downloadSocialAttachment(ctx context.Context, attachment domain.SocialAttachment) (domain.SocialAttachment, error) {
	reader, writer := io.Pipe()
	downloadDone := make(chan error, 1)
	go func() {
		err := s.cloudNodeManager.DownloadSocialAttachment(ctx, attachment.ID, writer)
		_ = writer.CloseWithError(err)
		downloadDone <- err
	}()
	cached, err := s.socialAttachmentCache.SaveExpected(ctx, reader, attachment.SizeBytes, attachment.SHA256)
	_ = reader.Close()
	downloadErr := <-downloadDone
	if err != nil {
		return domain.SocialAttachment{}, err
	}
	if downloadErr != nil {
		return domain.SocialAttachment{}, downloadErr
	}
	attachment.LocalPath = cached.Path
	attachment.Status = domain.SocialAttachmentAvailable
	attachment.UpdatedAt = time.Now().UTC()
	attachmentStore, ok := s.store.(store.SocialAttachmentStore)
	if !ok {
		return domain.SocialAttachment{}, errors.New("本机附件存储不可用")
	}
	if err := attachmentStore.UpsertSocialAttachments(context.Background(), []domain.SocialAttachment{attachment}); err != nil {
		return domain.SocialAttachment{}, err
	}
	s.publishSocialAttachmentUpdate(attachment.ID)
	return attachment, nil
}

func (s *Server) publishSocialAttachmentUpdate(attachmentID string) {
	payload, _ := json.Marshal(map[string]any{"type": "social_attachment.updated", "data": map[string]string{"attachment_id": attachmentID}})
	s.friendEvents.publish(payload)
}

func (s *Server) resumeSocialAttachmentDownloads() {
	attachmentStore, ok := s.store.(store.SocialAttachmentStore)
	if !ok {
		return
	}
	items, err := attachmentStore.ListPendingSocialAttachments(context.Background(), time.Now().UTC())
	if err != nil {
		return
	}
	for _, item := range items {
		s.queueSocialAttachmentDownload(item)
	}
}

func (s *Server) openSocialAttachment(attachment domain.SocialAttachment) (*os.File, error) {
	if s.socialAttachmentCache == nil || attachment.LocalPath == "" {
		return nil, errors.New("附件尚未下载")
	}
	return s.socialAttachmentCache.Open(attachment.LocalPath)
}
