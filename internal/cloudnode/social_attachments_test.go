package cloudnode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestManagerStreamsSocialAttachmentUploadAndDownload(t *testing.T) {
	content := []byte("online attachment content")
	digest := sha256.Sum256(content)
	id := "5b52fd7e-d549-462a-b8fb-61a97df9a005"
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/social-attachments":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("解析上传表单失败: %v", err)
			}
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			uploaded, _ := io.ReadAll(file)
			if r.FormValue("id") != id || r.FormValue("target_type") != "friend" || r.FormValue("target_id") != "friend-1" || header.Filename != "计划.zip" || !bytes.Equal(uploaded, content) {
				t.Fatalf("上传内容错误: form=%v filename=%q content=%q", r.MultipartForm.Value, header.Filename, uploaded)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"attachment": map[string]any{"id": id, "sha256": hex.EncodeToString(digest[:])}}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/social-attachments/"+id+"/content":
			_, _ = w.Write(content)
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()
	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	if err := manager.saveAccountCredential(accountCredential{
		Version: 1, ServerURL: remote.URL, AccessToken: "access", RefreshToken: "refresh",
		User: map[string]any{"id": "user"}, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	response, err := manager.UploadSocialAttachment(context.Background(), SocialAttachmentUpload{
		ID: id, TargetType: "friend", TargetID: "friend-1", Name: "计划.zip", SizeBytes: int64(len(content)),
		Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(content)), nil },
	})
	if err != nil || response.Status != http.StatusOK {
		t.Fatalf("上传失败: status=%d body=%s err=%v", response.Status, response.Body, err)
	}
	var downloaded bytes.Buffer
	if err := manager.DownloadSocialAttachment(context.Background(), id, &downloaded); err != nil || !bytes.Equal(downloaded.Bytes(), content) {
		t.Fatalf("下载失败: %q err=%v", downloaded.Bytes(), err)
	}
}
