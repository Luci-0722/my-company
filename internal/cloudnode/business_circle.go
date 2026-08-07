package cloudnode

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

const maximumBusinessCircleImageBytes int64 = 10 << 20

type BusinessCircleAgent struct {
	EmployeeID string `json:"employee_id"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Appearance string `json:"appearance"`
}

type BusinessCircleImageUpload struct {
	ID        string
	Name      string
	SizeBytes int64
	Open      func() (io.ReadCloser, error)
	Agent     *BusinessCircleAgent
}

func (m *Manager) DoBusinessCircleRequest(ctx context.Context, method, path string, body []byte, agent BusinessCircleAgent) (SocialResponse, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	account, err := m.loadAccountCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	node, err := m.loadCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	response, err := m.doBusinessCircleHTTP(ctx, account, node, method, path, body, &agent)
	if err != nil || response.Status != http.StatusUnauthorized {
		return response, err
	}
	account, err = m.refreshAccount(ctx, account)
	if err != nil {
		return response, err
	}
	return m.doBusinessCircleHTTP(ctx, account, node, method, path, body, &agent)
}

func (m *Manager) UploadBusinessCircleImage(ctx context.Context, input BusinessCircleImageUpload) (SocialResponse, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	account, err := m.loadAccountCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	node, err := m.loadCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	response, err := m.doBusinessCircleImageUpload(ctx, account, node, input)
	if err != nil || response.Status != http.StatusUnauthorized {
		return response, err
	}
	account, err = m.refreshAccount(ctx, account)
	if err != nil {
		return response, err
	}
	return m.doBusinessCircleImageUpload(ctx, account, node, input)
}

func (m *Manager) doBusinessCircleHTTP(ctx context.Context, account accountCredential, node storedCredential, method, path string, body []byte, agent *BusinessCircleAgent) (SocialResponse, error) {
	request, err := http.NewRequestWithContext(ctx, method, account.ServerURL+path, bytes.NewReader(body))
	if err != nil {
		return SocialResponse{}, err
	}
	if len(body) > 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Authorization", "Bearer "+account.AccessToken)
	setBusinessCircleActorHeaders(request, node, agent)
	response, err := m.client.Do(request)
	if err != nil {
		return SocialResponse{}, ErrRemoteUnavailable
	}
	return readSocialResponse(response)
}

func (m *Manager) doBusinessCircleImageUpload(ctx context.Context, account accountCredential, node storedCredential, input BusinessCircleImageUpload) (SocialResponse, error) {
	file, err := input.Open()
	if err != nil {
		return SocialResponse{}, err
	}
	var prefix bytes.Buffer
	writer := multipart.NewWriter(&prefix)
	contentType := writer.FormDataContentType()
	if err := writer.WriteField("id", input.ID); err != nil {
		_ = file.Close()
		return SocialResponse{}, err
	}
	if _, err := writer.CreateFormFile("file", input.Name); err != nil {
		_ = file.Close()
		return SocialResponse{}, err
	}
	footer := "\r\n--" + writer.Boundary() + "--\r\n"
	body := &multiReadCloser{Reader: io.MultiReader(&prefix, io.LimitReader(file, maximumBusinessCircleImageBytes+1), strings.NewReader(footer)), closer: file}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, account.ServerURL+"/v1/business-circle/images", body)
	if err != nil {
		_ = body.Close()
		return SocialResponse{}, err
	}
	if input.SizeBytes > 0 {
		request.ContentLength = int64(prefix.Len()) + input.SizeBytes + int64(len(footer))
	}
	request.Header.Set("Authorization", "Bearer "+account.AccessToken)
	request.Header.Set("Content-Type", contentType)
	setBusinessCircleActorHeaders(request, node, input.Agent)
	client := *m.client
	client.Timeout = 2 * time.Minute
	response, err := client.Do(request)
	if err != nil {
		return SocialResponse{}, ErrRemoteUnavailable
	}
	return readSocialResponse(response)
}

func setBusinessCircleActorHeaders(request *http.Request, node storedCredential, agent *BusinessCircleAgent) {
	if agent == nil {
		return
	}
	envelope := struct {
		CompanyID string `json:"company_id"`
		BusinessCircleAgent
	}{CompanyID: node.Company.ID, BusinessCircleAgent: *agent}
	raw, _ := json.Marshal(envelope)
	request.Header.Set("X-MyCompany-Agent", base64.RawURLEncoding.EncodeToString(raw))
	request.Header.Set("X-MyCompany-Node-Secret", node.NodeSecret)
}
