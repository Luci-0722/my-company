package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"nocode_go/internal/cloudnode"
)

const localBusinessImageBodyLimit = (10 << 20) + (64 << 10)

func (s *Server) handleLocalBusinessCircleImageUpload(w http.ResponseWriter, r *http.Request) {
	if s.cloudNodeManager == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("商务圈服务暂时不可用"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, localBusinessImageBodyLimit)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("图片格式无效"))
		return
	}
	imageID := ""
	for {
		part, nextErr := reader.NextPart()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			writeError(w, http.StatusBadRequest, errors.New("图片格式无效"))
			return
		}
		if part.FileName() == "" {
			value, readErr := io.ReadAll(io.LimitReader(part, 4097))
			_ = part.Close()
			if readErr != nil || len(value) > 4096 || part.FormName() != "id" {
				writeError(w, http.StatusBadRequest, errors.New("图片字段无效"))
				return
			}
			imageID = strings.TrimSpace(string(value))
			continue
		}
		if part.FormName() != "file" || imageID == "" {
			_ = part.Close()
			writeError(w, http.StatusBadRequest, errors.New("图片信息不完整"))
			return
		}
		fileName := filepath.Base(part.FileName())
		temporary, err := os.CreateTemp("", "nocode-business-circle-*")
		if err != nil {
			_ = part.Close()
			writeError(w, http.StatusInternalServerError, errors.New("暂时无法处理图片"))
			return
		}
		temporaryPath := temporary.Name()
		defer os.Remove(temporaryPath)
		written, copyErr := io.Copy(temporary, io.LimitReader(part, (10<<20)+1))
		_ = part.Close()
		closeErr := temporary.Close()
		if copyErr != nil || closeErr != nil || written < 1 || written > 10<<20 {
			writeError(w, http.StatusBadRequest, errors.New("单张图片不能超过 10MB"))
			return
		}
		response, uploadErr := s.cloudNodeManager.UploadBusinessCircleImage(r.Context(), cloudnode.BusinessCircleImageUpload{
			ID: imageID, Name: fileName, SizeBytes: written,
			Open: func() (io.ReadCloser, error) { return os.Open(temporaryPath) },
		})
		response.Body = rewriteBusinessCircleURLs(response.Body)
		s.writeSocialProxyResponse(w, response, uploadErr)
		return
	}
	writeError(w, http.StatusBadRequest, errors.New("请选择要上传的图片"))
}

func rewriteBusinessCircleURLs(body []byte) []byte {
	if !json.Valid(body) {
		return body
	}
	return []byte(strings.ReplaceAll(
		string(body),
		`"/v1/business-circle/images/`,
		`"/api/social/business-circle/images/`,
	))
}
