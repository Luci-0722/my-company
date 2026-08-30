package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"

	"nocode_go/internal/cloudnode"
)

type cloudNodeBindingStartRequest struct {
	CompanyName string `json:"companyName"`
}

func (s *Server) handleCloudNodeBindingStatus(w http.ResponseWriter, _ *http.Request) {
	if s.cloudNodeManager == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("云端节点连接尚未初始化"))
		return
	}
	status, err := s.cloudNodeManager.CurrentStatus()
	if err != nil {
		writeCloudNodeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleCloudNodeBindingStart(w http.ResponseWriter, r *http.Request) {
	if s.cloudNodeManager == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("云端节点连接尚未初始化"))
		return
	}
	var request cloudNodeBindingStartRequest
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求内容无效"))
		return
	}
	hostname, _ := os.Hostname()
	hostname = strings.TrimSpace(hostname)
	if hostname == "" {
		hostname = "My Company Mac"
	}
	status, err := s.cloudNodeManager.StartBinding(
		r.Context(),
		request.CompanyName,
		hostname,
		runtime.GOOS+"-"+runtime.GOARCH,
		"",
	)
	if err != nil {
		writeCloudNodeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, status)
}

func (s *Server) handleCloudNodeDeviceReconnect(w http.ResponseWriter, r *http.Request) {
	if s.cloudNodeManager == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("云端节点连接尚未初始化"))
		return
	}
	status, err := s.cloudNodeManager.StartDeviceReconnect(r.Context())
	if err != nil {
		writeCloudNodeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, status)
}

func (s *Server) handleCloudNodeBindingPoll(w http.ResponseWriter, r *http.Request) {
	if s.cloudNodeManager == nil {
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("云端节点连接尚未初始化"))
		return
	}
	status, err := s.cloudNodeManager.PollBinding(r.Context())
	if err != nil {
		writeCloudNodeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func writeCloudNodeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, cloudnode.ErrInvalidServerURL):
		writeError(w, http.StatusServiceUnavailable, fmt.Errorf("云端连接暂不可用，请更新应用或联系支持"))
	case errors.Is(err, cloudnode.ErrInvalidCompanyName):
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先设置公司名称"))
	case errors.Is(err, cloudnode.ErrAlreadyConnected):
		writeError(w, http.StatusConflict, fmt.Errorf("本机已经连接云端公司"))
	case errors.Is(err, cloudnode.ErrNotConnected):
		writeError(w, http.StatusConflict, fmt.Errorf("请先连接云端公司"))
	case errors.Is(err, cloudnode.ErrNoPendingBinding):
		writeError(w, http.StatusConflict, fmt.Errorf("当前没有等待确认的绑定"))
	case errors.Is(err, cloudnode.ErrBindingExpired):
		writeError(w, http.StatusGone, fmt.Errorf("二维码已过期，请重新发起连接"))
	case errors.Is(err, cloudnode.ErrRemoteUnavailable):
		writeError(w, http.StatusBadGateway, fmt.Errorf("暂时无法连接云端，请检查网络后重试"))
	case errors.Is(err, cloudnode.ErrRemoteRejected):
		writeError(w, http.StatusBadGateway, fmt.Errorf("云端暂时无法完成连接，请稍后重试"))
	case errors.Is(err, cloudnode.ErrCredentialStorage):
		writeError(w, http.StatusInternalServerError, fmt.Errorf("节点凭据保存失败，请检查本机配置目录权限"))
	default:
		writeError(w, http.StatusInternalServerError, fmt.Errorf("云端节点连接失败"))
	}
}
