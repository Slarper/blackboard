package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

var (
	errBodyEmpty    = errors.New("请求体不能为空")
	errBodyInvalid  = errors.New("请求体不是有效的 JSON")
	errBodyTooLarge = fmt.Errorf("请求体过大（上限 %d 字节）", maxRequestBody)
)

// Server 提供 /api/* JSON 接口和内嵌前端静态资源。
type Server struct {
	store    *Store
	dataPath string
	port     int
	webFS    fs.FS

	shutdownOnce sync.Once
	shutdownCh   chan struct{}
}

// NewServer 创建 HTTP 处理器。webFS 是内嵌 web/ 目录；数据路径与端口用于 /api/meta。
func NewServer(store *Store, dataPath string, port int) *Server {
	webFS, err := fs.Sub(webEmbed, "web")
	if err != nil {
		panic(fmt.Sprintf("内嵌 web 资源无效：%v", err))
	}
	return &Server{
		store:      store,
		dataPath:   dataPath,
		port:       port,
		webFS:      webFS,
		shutdownCh: make(chan struct{}),
	}
}

// Handler 返回可以直接交给 http.Server 的处理器。
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.handle)
}

// ShutdownRequested 在 POST /api/shutdown 被调用后关闭，main 用它触发优雅退出。
func (s *Server) ShutdownRequested() <-chan struct{} {
	return s.shutdownCh
}

func (s *Server) requestShutdown() {
	s.shutdownOnce.Do(func() {
		close(s.shutdownCh)
	})
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	// 本地应用也统一禁止缓存，前端每次请求都拿最新状态。
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		s.handleAPI(w, r)
		return
	}
	s.serveStatic(w, r)
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/api")
	trimmed := strings.Trim(rel, "/")
	if trimmed == "" {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	parts := strings.Split(trimmed, "/")

	switch parts[0] {
	case "health":
		if len(parts) != 1 {
			writeError(w, http.StatusNotFound, "接口不存在")
			return
		}
		if r.Method != http.MethodGet {
			methodNotAllowed(w, "GET")
			return
		}
		writeJSON(w, http.StatusOK, healthResponse{App: appName, Version: appVersion, Status: "ok"})

	case "meta":
		if len(parts) != 1 {
			writeError(w, http.StatusNotFound, "接口不存在")
			return
		}
		if r.Method != http.MethodGet {
			methodNotAllowed(w, "GET")
			return
		}
		writeJSON(w, http.StatusOK, metaResponse{
			App:      appName,
			Version:  appVersion,
			DataPath: s.dataPath,
			Port:     s.port,
		})

	case "state":
		if len(parts) != 1 {
			writeError(w, http.StatusNotFound, "接口不存在")
			return
		}
		if r.Method != http.MethodGet {
			methodNotAllowed(w, "GET")
			return
		}
		writeJSON(w, http.StatusOK, s.store.Snapshot())

	case "shutdown":
		if len(parts) != 1 {
			writeError(w, http.StatusNotFound, "接口不存在")
			return
		}
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		// 先完整写出 200 并 flush，再异步通知 main 优雅关闭。
		writeJSON(w, http.StatusOK, shutdownResponse{Status: "shutting down"})
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		time.AfterFunc(100*time.Millisecond, s.requestShutdown)

	case "items":
		s.handleItems(w, r, parts)

	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (s *Server) handleItems(w http.ResponseWriter, r *http.Request, parts []string) {
	switch {
	case len(parts) == 1:
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		s.handleCreateItem(w, r)

	case len(parts) == 2 && parts[1] != "":
		switch r.Method {
		case http.MethodPatch:
			s.handleUpdateItem(w, r, parts[1])
		case http.MethodDelete:
			s.handleDeleteItem(w, r, parts[1])
		default:
			methodNotAllowed(w, "PATCH, DELETE")
		}

	case len(parts) == 3 && parts[1] != "" && parts[2] == "events":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		s.handleAddEvent(w, r, parts[1])

	case len(parts) == 3 && parts[1] != "" && parts[2] == "close":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		s.handleCloseItem(w, r, parts[1])

	case len(parts) == 3 && parts[1] != "" && parts[2] == "reopen":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, "POST")
			return
		}
		s.handleReopenItem(w, r, parts[1])

	case len(parts) == 4 && parts[1] != "" && parts[2] == "events" && parts[3] != "":
		if r.Method != http.MethodPatch {
			methodNotAllowed(w, "PATCH")
			return
		}
		s.handleUpdateEvent(w, r, parts[1], parts[3])

	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (s *Server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(w, r) {
		return
	}
	var req createItemRequest
	if err := readJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.store.CreateItem(req.Subject, req.Person, req.StartText, req.StartTimestamp)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleUpdateItem(w http.ResponseWriter, r *http.Request, id string) {
	if !requireJSON(w, r) {
		return
	}
	var req updateItemRequest
	if err := readJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.store.UpdateItem(id, req.Subject, req.Person)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleAddEvent(w http.ResponseWriter, r *http.Request, id string) {
	if !requireJSON(w, r) {
		return
	}
	var req eventRequest
	if err := readJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.store.AddEvent(id, req.Text, req.Timestamp)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleCloseItem(w http.ResponseWriter, r *http.Request, id string) {
	if !requireJSON(w, r) {
		return
	}
	var req eventRequest
	if err := readJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.store.CloseItem(id, req.Text, req.Timestamp)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleReopenItem(w http.ResponseWriter, r *http.Request, id string) {
	// 该接口无请求体，因此不要求 Content-Type: application/json。
	item, err := s.store.ReopenItem(id)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleUpdateEvent(w http.ResponseWriter, r *http.Request, id, eventID string) {
	if !requireJSON(w, r) {
		return
	}
	var req updateEventRequest
	if err := readJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := s.store.UpdateEvent(id, eventID, req.Text, req.Timestamp)
	if err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request, id string) {
	// 该接口无请求体，因此不要求 Content-Type: application/json。
	if err := s.store.DeleteItem(id); err != nil {
		s.writeStoreError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeStoreError 把 Store 的领域错误统一映射到 HTTP 状态码。
func (s *Server) writeStoreError(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr *ValidationError
	switch {
	case errors.As(err, &validationErr):
		writeError(w, http.StatusBadRequest, validationErr.Message)
	case errors.Is(err, errItemNotFound), errors.Is(err, errEventNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errItemClosed), errors.Is(err, errClosedNoAppend), errors.Is(err, errItemNotClosed):
		writeError(w, http.StatusConflict, err.Error())
	default:
		log.Printf("%s %s 处理失败：%v", r.Method, r.URL.Path, err)
		writeError(w, http.StatusInternalServerError, "服务器内部错误，请查看 app.log")
	}
}

// serveStatic 只服务内嵌 web/ 中的实际文件；目录只会尝试 index.html，永不列出目录。
func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, "GET, HEAD")
		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}

	data, err := fs.ReadFile(s.webFS, name)
	if err != nil && name != "index.html" {
		// 目录请求不列目录，只尝试目录下的 index.html。
		alt := path.Join(name, "index.html")
		if altData, altErr := fs.ReadFile(s.webFS, alt); altErr == nil {
			name, data, err = alt, altData, nil
		}
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}

	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func requireJSON(w http.ResponseWriter, r *http.Request) bool {
	contentType := strings.TrimSpace(r.Header.Get("Content-Type"))
	if contentType == "" {
		writeError(w, http.StatusBadRequest, "写操作必须使用 Content-Type: application/json")
		return false
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		writeError(w, http.StatusBadRequest, "Content-Type 必须为 application/json")
		return false
	}
	return true
}

// readJSONBody 读取并解析请求体，强制 1 MiB 上限，且只接受单个 JSON 值。
func readJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errBodyTooLarge
		}
		return errBodyInvalid
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return errBodyEmpty
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(dst); err != nil {
		return errBodyInvalid
	}
	// 解析后必须正好到 EOF；多余 JSON 值或尾随垃圾都拒绝。
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errBodyInvalid
	}
	return nil
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

type healthResponse struct {
	App     string `json:"app"`
	Version string `json:"version"`
	Status  string `json:"status"`
}

type metaResponse struct {
	App      string `json:"app"`
	Version  string `json:"version"`
	DataPath string `json:"dataPath"`
	Port     int    `json:"port"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type shutdownResponse struct {
	Status string `json:"status"`
}

type createItemRequest struct {
	Subject        string `json:"subject"`
	Person         string `json:"person"`
	StartText      string `json:"startText"`
	StartTimestamp string `json:"startTimestamp"`
}

type updateItemRequest struct {
	Subject *string `json:"subject"`
	Person  *string `json:"person"`
}

type eventRequest struct {
	Text      string `json:"text"`
	Timestamp string `json:"timestamp"`
}

type updateEventRequest struct {
	Text      *string `json:"text"`
	Timestamp *string `json:"timestamp"`
}
