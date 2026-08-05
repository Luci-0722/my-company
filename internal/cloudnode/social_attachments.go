package cloudnode

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maximumSocialAttachmentBytes int64 = 50 << 20

// SocialAttachmentUpload 描述一份待上传的本机在线聊天附件。
type SocialAttachmentUpload struct {
	ID         string
	TargetType string
	TargetID   string
	Name       string
	SizeBytes  int64
	Open       func() (io.ReadCloser, error)
}

// UploadSocialAttachment 流式上传附件，并在访问令牌过期时重新打开文件重试。
func (m *Manager) UploadSocialAttachment(ctx context.Context, input SocialAttachmentUpload) (SocialResponse, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	credential, err := m.loadAccountCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	response, err := m.doSocialAttachmentUpload(ctx, credential, input)
	if err != nil || response.Status != http.StatusUnauthorized {
		return response, err
	}
	credential, err = m.refreshAccount(ctx, credential)
	if err != nil {
		return response, err
	}
	return m.doSocialAttachmentUpload(ctx, credential, input)
}

func (m *Manager) doSocialAttachmentUpload(ctx context.Context, credential accountCredential, input SocialAttachmentUpload) (SocialResponse, error) {
	file, err := input.Open()
	if err != nil {
		return SocialResponse{}, err
	}
	var prefix bytes.Buffer
	multipartWriter := multipart.NewWriter(&prefix)
	contentType := multipartWriter.FormDataContentType()
	if err := multipartWriter.WriteField("id", input.ID); err != nil {
		_ = file.Close()
		return SocialResponse{}, err
	}
	if err := multipartWriter.WriteField("target_type", input.TargetType); err != nil {
		_ = file.Close()
		return SocialResponse{}, err
	}
	if err := multipartWriter.WriteField("target_id", input.TargetID); err != nil {
		_ = file.Close()
		return SocialResponse{}, err
	}
	if _, err := multipartWriter.CreateFormFile("file", input.Name); err != nil {
		_ = file.Close()
		return SocialResponse{}, err
	}
	footer := "\r\n--" + multipartWriter.Boundary() + "--\r\n"
	body := &multiReadCloser{Reader: io.MultiReader(&prefix, io.LimitReader(file, maximumSocialAttachmentBytes+1), strings.NewReader(footer)), closer: file}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, credential.ServerURL+"/v1/social-attachments", body)
	if err != nil {
		_ = body.Close()
		return SocialResponse{}, err
	}
	if input.SizeBytes > 0 {
		request.ContentLength = int64(prefix.Len()) + input.SizeBytes + int64(len(footer))
	}
	request.Header.Set("Authorization", "Bearer "+credential.AccessToken)
	request.Header.Set("Content-Type", contentType)
	client := *m.client
	client.Timeout = 2 * time.Minute
	response, err := client.Do(request)
	if err != nil {
		return SocialResponse{}, ErrRemoteUnavailable
	}
	return readSocialResponse(response)
}

type multiReadCloser struct {
	io.Reader
	closer io.Closer
}

func (r *multiReadCloser) Close() error {
	return r.closer.Close()
}

// DownloadSocialAttachment 把云端临时附件流式写入目标 Writer。
func (m *Manager) DownloadSocialAttachment(ctx context.Context, attachmentID string, target io.Writer) error {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	credential, err := m.loadAccountCredential()
	if err != nil {
		return err
	}
	response, err := m.openSocialAttachment(ctx, credential, attachmentID)
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusUnauthorized {
		_ = response.Body.Close()
		credential, err = m.refreshAccount(ctx, credential)
		if err != nil {
			return err
		}
		response, err = m.openSocialAttachment(ctx, credential, attachmentID)
		if err != nil {
			return err
		}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return ErrRemoteRejected
	}
	written, err := io.Copy(target, io.LimitReader(response.Body, maximumSocialAttachmentBytes+1))
	if err != nil {
		return ErrRemoteUnavailable
	}
	if written > maximumSocialAttachmentBytes {
		return ErrRemoteRejected
	}
	return nil
}

func (m *Manager) openSocialAttachment(ctx context.Context, credential accountCredential, attachmentID string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		credential.ServerURL+"/v1/social-attachments/"+url.PathEscape(attachmentID)+"/content", nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+credential.AccessToken)
	client := *m.client
	client.Timeout = 2 * time.Minute
	response, err := client.Do(request)
	if err != nil {
		return nil, ErrRemoteUnavailable
	}
	return response, nil
}

func readSocialResponse(response *http.Response) (SocialResponse, error) {
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, socialResponseLimit+1))
	if err != nil || len(content) > socialResponseLimit {
		return SocialResponse{}, ErrRemoteUnavailable
	}
	contentType := response.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	return SocialResponse{Status: response.StatusCode, ContentType: contentType, Body: content}, nil
}
