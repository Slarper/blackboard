package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type testHTTPServer struct {
	store      *Store
	server     *Server
	httpServer *httptest.Server
	dataPath   string
}

func newTestHTTPServer(t *testing.T) *testHTTPServer {
	t.Helper()
	dataPath := filepath.Join(t.TempDir(), "blackboard.json")
	store, err := NewStore(dataPath, nil)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	server := NewServer(store, dataPath, 8799)
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return &testHTTPServer{
		store:      store,
		server:     server,
		httpServer: httpServer,
		dataPath:   dataPath,
	}
}

func encodeTestPayload(payload any) ([]byte, error) {
	switch value := payload.(type) {
	case nil:
		return nil, nil
	case string:
		return []byte(value), nil
	case []byte:
		return value, nil
	default:
		return json.Marshal(value)
	}
}

func doTestRequest(client *http.Client, baseURL, method, apiPath string, payload any, contentType string) (*http.Response, []byte, error) {
	raw, err := encodeTestPayload(payload)
	if err != nil {
		return nil, nil, err
	}
	var body io.Reader
	if raw != nil {
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, baseURL+apiPath, body)
	if err != nil {
		return nil, nil, err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, nil, err
	}
	return response, data, nil
}

func (ts *testHTTPServer) do(t *testing.T, method, apiPath string, payload any, contentType string) (*http.Response, []byte) {
	t.Helper()
	response, body, err := doTestRequest(ts.httpServer.Client(), ts.httpServer.URL, method, apiPath, payload, contentType)
	if err != nil {
		t.Fatalf("%s %s: %v", method, apiPath, err)
	}
	return response, body
}

func (ts *testHTTPServer) createItem(t *testing.T, subject string) Item {
	t.Helper()
	response, body := ts.do(t, http.MethodPost, "/api/items", map[string]any{"subject": subject}, "application/json")
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("创建事项失败：status=%d body=%s", response.StatusCode, body)
	}
	return decodeTestItem(t, body)
}

func decodeTestItem(t *testing.T, body []byte) Item {
	t.Helper()
	var item Item
	if err := json.Unmarshal(body, &item); err != nil {
		t.Fatalf("响应不是事项 JSON：%v；body=%s", err, body)
	}
	return item
}

func decodeTestState(t *testing.T, body []byte) State {
	t.Helper()
	var state State
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatalf("响应不是状态 JSON：%v；body=%s", err, body)
	}
	return state
}

func assertJSONResponse(t *testing.T, response *http.Response) {
	t.Helper()
	if contentType := response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type = %q，期望 application/json", contentType)
	}
}

func decodeTestError(t *testing.T, body []byte) string {
	t.Helper()
	var errResponse errorResponse
	if err := json.Unmarshal(body, &errResponse); err != nil {
		t.Fatalf("错误响应不是 JSON：%v；body=%s", err, body)
	}
	if errResponse.Error == "" {
		t.Fatalf("错误响应缺少 error 字段：%s", body)
	}
	return errResponse.Error
}

func TestAPIHealthMetaState(t *testing.T) {
	ts := newTestHTTPServer(t)

	response, body := ts.do(t, http.MethodGet, "/api/health", nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}
	assertJSONResponse(t, response)
	if got := response.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	var health healthResponse
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("health JSON: %v", err)
	}
	if health.App != "blackboard" || health.Version != "1.0.0" || health.Status != "ok" {
		t.Errorf("health = %+v", health)
	}

	response, body = ts.do(t, http.MethodGet, "/api/meta", nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("meta status = %d", response.StatusCode)
	}
	assertJSONResponse(t, response)
	var meta metaResponse
	if err := json.Unmarshal(body, &meta); err != nil {
		t.Fatalf("meta JSON: %v", err)
	}
	if meta.App != "blackboard" || meta.Version != "1.0.0" {
		t.Errorf("meta = %+v", meta)
	}
	if meta.DataPath != ts.dataPath {
		t.Errorf("meta.dataPath = %q，期望 %q", meta.DataPath, ts.dataPath)
	}
	if meta.Port != 8799 {
		t.Errorf("meta.port = %d", meta.Port)
	}

	response, body = ts.do(t, http.MethodGet, "/api/state", nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("state status = %d", response.StatusCode)
	}
	assertJSONResponse(t, response)
	state := decodeTestState(t, body)
	if state.Version != 1 || state.NextSeq != 1 {
		t.Errorf("state = %+v", state)
	}
	if state.Items == nil || len(state.Items) != 0 {
		t.Errorf("items 应为空数组而不是 null：%#v", state.Items)
	}
	if !bytes.Contains(body, []byte(`"items":[]`)) {
		t.Errorf("空状态应输出 items:[]：%s", body)
	}
}

func TestAPICreateAndUpdateItem(t *testing.T) {
	ts := newTestHTTPServer(t)

	response, body := ts.do(t, http.MethodPost, "/api/items", map[string]any{
		"subject": "  API 事项  ",
		"person":  "",
	}, "application/json; charset=utf-8")
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("创建 status = %d body=%s", response.StatusCode, body)
	}
	assertJSONResponse(t, response)
	item := decodeTestItem(t, body)

	if item.Subject != "API 事项" {
		t.Errorf("subject = %q", item.Subject)
	}
	if item.Person != "" {
		t.Errorf("person = %q，期望空串", item.Person)
	}
	if item.Seq != 1 {
		t.Errorf("seq = %d", item.Seq)
	}
	if item.Tags == nil || len(item.Tags) != 0 {
		t.Errorf("tags = %#v", item.Tags)
	}
	if item.ClosedAt != nil {
		t.Errorf("closedAt 应为 nil")
	}
	if len(item.Events) != 1 || item.Events[0].Text != defaultStartText {
		t.Errorf("events = %+v", item.Events)
	}
	assertUUIDv4(t, item.ID)
	assertUUIDv4(t, item.Events[0].ID)
	assertRFC3339(t, item.CreatedAt)
	assertRFC3339(t, item.UpdatedAt)
	assertRFC3339(t, item.Events[0].Timestamp)
	if !bytes.Contains(body, []byte(`"closedAt":null`)) {
		t.Errorf("响应应包含 closedAt:null：%s", body)
	}

	// 显式提供 person / startText / startTimestamp。
	response, body = ts.do(t, http.MethodPost, "/api/items", map[string]any{
		"subject":        "第二事项",
		"person":         "张三",
		"startText":      "开始处理",
		"startTimestamp": "2026-01-02T03:04:05+08:00",
	}, "application/json")
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("创建第二条 status = %d body=%s", response.StatusCode, body)
	}
	second := decodeTestItem(t, body)
	if second.Person != "张三" || second.Events[0].Text != "开始处理" || second.Events[0].Timestamp != "2026-01-02T03:04:05+08:00" {
		t.Errorf("显式字段未生效：%+v", second)
	}
	if second.Seq != 2 {
		t.Errorf("第二条 seq = %d", second.Seq)
	}

	// PATCH 主题与人员。
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+item.ID, map[string]any{
		"subject": "改名后",
		"person":  "李四",
	}, "application/json")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("PATCH status = %d body=%s", response.StatusCode, body)
	}
	updated := decodeTestItem(t, body)
	if updated.Subject != "改名后" || updated.Person != "李四" {
		t.Errorf("PATCH 结果 = %+v", updated)
	}

	// person 允许空串。
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+item.ID, map[string]any{"person": ""}, "application/json")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("PATCH 清空 person status = %d body=%s", response.StatusCode, body)
	}
	updated = decodeTestItem(t, body)
	if updated.Person != "" || updated.Subject != "改名后" {
		t.Errorf("清空 person 结果 = %+v", updated)
	}

	// 空 body（无字段）不改变字段。
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+item.ID, map[string]any{}, "application/json")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("空 PATCH status = %d body=%s", response.StatusCode, body)
	}
	if got := decodeTestItem(t, body); got.Subject != "改名后" || got.Person != "" {
		t.Errorf("空 PATCH 修改了字段：%+v", got)
	}

	// 追加进展。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/events", map[string]any{
		"text":      " 第一条进展 ",
		"timestamp": "2026-02-03T04:05:06+08:00",
	}, "application/json")
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("追加进展 status = %d body=%s", response.StatusCode, body)
	}
	updated = decodeTestItem(t, body)
	if len(updated.Events) != 2 || updated.Events[1].Text != "第一条进展" || updated.Events[1].Timestamp != "2026-02-03T04:05:06+08:00" {
		t.Errorf("追加进展结果 = %+v", updated.Events)
	}
	assertUUIDv4(t, updated.Events[1].ID)

	response, body = ts.do(t, http.MethodGet, "/api/state", nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("state status = %d", response.StatusCode)
	}
	state := decodeTestState(t, body)
	if state.NextSeq != 3 || len(state.Items) != 2 {
		t.Errorf("state = nextSeq:%d items:%d", state.NextSeq, len(state.Items))
	}
	if state.Items[0].Seq != 1 || state.Items[1].Seq != 2 {
		t.Errorf("items 未按 seq 升序：%+v", state.Items)
	}
}

func TestAPICloseReopenAndEditClosingEvent(t *testing.T) {
	ts := newTestHTTPServer(t)
	item := ts.createItem(t, "待关闭事项")

	response, body := ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/events", map[string]any{
		"text":      "关闭前的进展",
		"timestamp": "2026-02-03T04:05:06+08:00",
	}, "application/json")
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("准备进展 status = %d body=%s", response.StatusCode, body)
	}
	item = decodeTestItem(t, body)

	response, body = ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/close", map[string]any{
		"text":      "处理完毕",
		"timestamp": "2026-03-04T05:06:07+08:00",
	}, "application/json")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("关闭 status = %d body=%s", response.StatusCode, body)
	}
	closed := decodeTestItem(t, body)
	if closed.ClosedAt == nil || *closed.ClosedAt != "2026-03-04T05:06:07+08:00" {
		t.Errorf("closedAt = %v", closed.ClosedAt)
	}
	if len(closed.Events) != 3 {
		t.Errorf("关闭后事件数 = %d", len(closed.Events))
	}
	closeEventID := closed.Events[len(closed.Events)-1].ID
	if closed.Events[len(closed.Events)-1].Text != "处理完毕" {
		t.Errorf("关闭事件文本 = %q", closed.Events[len(closed.Events)-1].Text)
	}

	// 关闭后禁止追加进展。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/events", map[string]any{"text": "关闭后"}, "application/json")
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("关闭后追加 status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)

	// 关闭后再关闭。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/close", map[string]any{"text": "再次关闭"}, "application/json")
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("重复关闭 status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)

	// 编辑关闭项末尾事件：同步 closedAt。
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+item.ID+"/events/"+closeEventID, map[string]any{
		"text":      "修正关闭说明",
		"timestamp": "2026-04-05T06:07:08+08:00",
	}, "application/json")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("编辑关闭事件 status = %d body=%s", response.StatusCode, body)
	}
	edited := decodeTestItem(t, body)
	lastEvent := edited.Events[len(edited.Events)-1]
	if lastEvent.Text != "修正关闭说明" || lastEvent.Timestamp != "2026-04-05T06:07:08+08:00" {
		t.Errorf("关闭事件未更新：%+v", lastEvent)
	}
	if edited.ClosedAt == nil || *edited.ClosedAt != "2026-04-05T06:07:08+08:00" {
		t.Errorf("closedAt 未同步：%v", edited.ClosedAt)
	}

	// 只改文本，closedAt 不变。
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+item.ID+"/events/"+closeEventID, map[string]any{
		"text": "仅改文本",
	}, "application/json")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("只改关闭事件文本 status = %d body=%s", response.StatusCode, body)
	}
	edited = decodeTestItem(t, body)
	if edited.ClosedAt == nil || *edited.ClosedAt != "2026-04-05T06:07:08+08:00" {
		t.Errorf("只改文本不应改 closedAt：%v", edited.ClosedAt)
	}

	// 重开：无 body、无 Content-Type 也应接受；移除末尾关闭事件并清空 closedAt。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/reopen", nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("重开 status = %d body=%s", response.StatusCode, body)
	}
	reopened := decodeTestItem(t, body)
	if reopened.ClosedAt != nil {
		t.Errorf("重开后 closedAt = %v", reopened.ClosedAt)
	}
	if len(reopened.Events) != 2 {
		t.Errorf("重开后事件数 = %d，期望 2", len(reopened.Events))
	}
	for _, event := range reopened.Events {
		if event.ID == closeEventID {
			t.Errorf("重开后仍保留关闭事件 %s", closeEventID)
		}
	}

	// 再次重开应 409。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/reopen", nil, "")
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("打开状态重开 status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)

	// 重开后可以继续追加进展。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+item.ID+"/events", map[string]any{"text": "重开后的进展"}, "application/json")
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("重开后追加进展 status = %d body=%s", response.StatusCode, body)
	}
}

func TestAPIDeleteAndSeqNotReused(t *testing.T) {
	ts := newTestHTTPServer(t)
	first := ts.createItem(t, "一")
	second := ts.createItem(t, "二")

	response, body := ts.do(t, http.MethodDelete, "/api/items/"+first.ID, nil, "")
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("删除 status = %d body=%s", response.StatusCode, body)
	}
	if len(body) != 0 {
		t.Errorf("204 响应不应有 body：%q", body)
	}

	response, body = ts.do(t, http.MethodDelete, "/api/items/"+first.ID, nil, "")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("重复删除 status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)

	response, body = ts.do(t, http.MethodGet, "/api/state", nil, "")
	state := decodeTestState(t, body)
	if len(state.Items) != 1 || state.Items[0].ID != second.ID || state.NextSeq != 3 {
		t.Errorf("删除后状态异常：%+v", state)
	}

	third := ts.createItem(t, "三")
	if third.Seq != 3 {
		t.Errorf("删除后 seq 被复用：%d", third.Seq)
	}
}

func TestAPIValidationAndErrors(t *testing.T) {
	ts := newTestHTTPServer(t)
	base := ts.createItem(t, "基线")

	// 建事项的非法输入。
	invalidCreateCases := []struct {
		name        string
		payload     any
		contentType string
	}{
		{name: "空主题", payload: map[string]any{"subject": "   "}, contentType: "application/json"},
		{name: "缺主题", payload: map[string]any{"person": "张三"}, contentType: "application/json"},
		{name: "非法开始时间", payload: map[string]any{"subject": "x", "startTimestamp": "不是时间"}, contentType: "application/json"},
		{name: "缺少 Content-Type", payload: map[string]any{"subject": "x"}, contentType: ""},
		{name: "错误 Content-Type", payload: map[string]any{"subject": "x"}, contentType: "text/plain"},
		{name: "空 body", payload: nil, contentType: "application/json"},
		{name: "非法 JSON", payload: "{not json", contentType: "application/json"},
		{name: "多个 JSON 值", payload: `{"subject":"a"}{"subject":"b"}`, contentType: "application/json"},
	}
	for _, testCase := range invalidCreateCases {
		t.Run("创建/"+testCase.name, func(t *testing.T) {
			response, body := ts.do(t, http.MethodPost, "/api/items", testCase.payload, testCase.contentType)
			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d，期望 400；body=%s", response.StatusCode, body)
			}
			assertJSONResponse(t, response)
			_ = decodeTestError(t, body)
		})
	}

	state := decodeTestState(t, mustGetBody(t, ts, "/api/state"))
	if len(state.Items) != 1 || state.Items[0].ID != base.ID {
		t.Errorf("非法创建不应新增事项：%d", len(state.Items))
	}

	// PATCH 非法。
	response, body := ts.do(t, http.MethodPatch, "/api/items/"+base.ID, map[string]any{"subject": "   "}, "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("空 subject PATCH status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)

	response, body = ts.do(t, http.MethodPatch, "/api/items/"+base.ID, map[string]any{"subject": "x"}, "")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("PATCH 缺 Content-Type status = %d body=%s", response.StatusCode, body)
	}

	response, body = ts.do(t, http.MethodPatch, "/api/items/"+base.ID, "{bad", "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("PATCH 非法 JSON status = %d body=%s", response.StatusCode, body)
	}

	response, body = ts.do(t, http.MethodPatch, "/api/items/未知事项", map[string]any{"subject": "x"}, "application/json")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("未知事项 PATCH status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)

	// 追加进展非法。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+base.ID+"/events", map[string]any{"text": "   "}, "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("空事件文本 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPost, "/api/items/"+base.ID+"/events", map[string]any{"text": "x", "timestamp": "bad"}, "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("非法事件时间 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPost, "/api/items/"+base.ID+"/events", map[string]any{"text": "x"}, "")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("追加进展缺 Content-Type status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPost, "/api/items/未知事项/events", map[string]any{"text": "x"}, "application/json")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("未知事项追加进展 status = %d body=%s", response.StatusCode, body)
	}

	// 关闭/重开非法。
	response, body = ts.do(t, http.MethodPost, "/api/items/"+base.ID+"/close", map[string]any{"text": "x", "timestamp": "bad"}, "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("关闭非法时间 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPost, "/api/items/"+base.ID+"/close", map[string]any{"text": "x"}, "")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("关闭缺 Content-Type status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPost, "/api/items/"+base.ID+"/reopen", nil, "")
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("打开状态重开 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPost, "/api/items/未知事项/close", map[string]any{"text": "x"}, "application/json")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("未知事项关闭 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPost, "/api/items/未知事项/reopen", nil, "")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("未知事项重开 status = %d body=%s", response.StatusCode, body)
	}

	// 编辑事件非法。
	startEventID := base.Events[0].ID
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+base.ID+"/events/"+startEventID, map[string]any{"text": "  "}, "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("空事件文本编辑 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+base.ID+"/events/"+startEventID, map[string]any{"timestamp": "bad"}, "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("非法事件时间编辑 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPatch, "/api/items/"+base.ID+"/events/不存在的事件", map[string]any{"text": "x"}, "application/json")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("未知事件编辑 status = %d body=%s", response.StatusCode, body)
	}
	response, body = ts.do(t, http.MethodPatch, "/api/items/未知事项/events/"+startEventID, map[string]any{"text": "x"}, "application/json")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("未知事项编辑事件 status = %d body=%s", response.StatusCode, body)
	}

	// 未知接口与错误方法。
	response, body = ts.do(t, http.MethodGet, "/api/not-exist", nil, "")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("未知接口 status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)

	response, body = ts.do(t, http.MethodGet, "/api/items", nil, "")
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("错误方法 status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)
	if got := response.Header.Get("Allow"); got != "POST" {
		t.Errorf("Allow = %q", got)
	}

	response, body = ts.do(t, http.MethodGet, "/api/shutdown", nil, "")
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("shutdown GET status = %d body=%s", response.StatusCode, body)
	}

	// 请求体超过 1 MiB。
	oversized := map[string]any{"subject": strings.Repeat("x", maxRequestBody+100)}
	response, body = ts.do(t, http.MethodPost, "/api/items", oversized, "application/json")
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("超大 body status = %d body=%s", response.StatusCode, body)
	}
	if message := decodeTestError(t, body); !strings.Contains(message, "过大") {
		t.Errorf("超大 body 错误消息 = %q", message)
	}
}

func TestAPIStoreFailureReturns500(t *testing.T) {
	ts := newTestHTTPServer(t)

	// 把 Store 的目标路径改成无法写入的目录，模拟落盘失败。
	ts.store.mu.Lock()
	ts.store.path = filepath.Join(t.TempDir(), "不存在的目录", "blackboard.json")
	ts.store.mu.Unlock()

	response, body := ts.do(t, http.MethodPost, "/api/items", map[string]any{"subject": "写入失败"}, "application/json")
	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("落盘失败 status = %d body=%s", response.StatusCode, body)
	}
	assertJSONResponse(t, response)
	_ = decodeTestError(t, body)

	// 失败的创建不应改变内存状态。
	state := decodeTestState(t, mustGetBody(t, ts, "/api/state"))
	if len(state.Items) != 0 {
		t.Errorf("落盘失败后内存状态被修改：%d 条", len(state.Items))
	}
}

func TestAPIStaticFilesAndDirectoryListingDisabled(t *testing.T) {
	ts := newTestHTTPServer(t)

	response, body := ts.do(t, http.MethodGet, "/", nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET / status = %d", response.StatusCode)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
		t.Errorf("GET / Content-Type = %q", response.Header.Get("Content-Type"))
	}
	if got := response.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET / Cache-Control = %q", got)
	}
	if len(body) == 0 {
		t.Errorf("GET / 返回空 body")
	}

	// 静态文件缺失返回 404，且不会暴露 seed 或目录列表。
	for _, apiPath := range []string{"/不存在.js", "/seed/blackboard.seed.json", "/../seed/blackboard.seed.json"} {
		response, _ = ts.do(t, http.MethodGet, apiPath, nil, "")
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s status = %d，期望 404", apiPath, response.StatusCode)
		}
	}

	// 不支持的方法。
	response, body = ts.do(t, http.MethodPost, "/", nil, "")
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST / status = %d body=%s", response.StatusCode, body)
	}
	_ = decodeTestError(t, body)
}

func TestAPIShutdown(t *testing.T) {
	ts := newTestHTTPServer(t)

	response, body := ts.do(t, http.MethodPost, "/api/shutdown", nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("shutdown status = %d body=%s", response.StatusCode, body)
	}
	assertJSONResponse(t, response)
	var shutdown shutdownResponse
	if err := json.Unmarshal(body, &shutdown); err != nil {
		t.Fatalf("shutdown JSON: %v", err)
	}
	if shutdown.Status == "" {
		t.Errorf("shutdown 响应缺少 status")
	}

	select {
	case <-ts.server.ShutdownRequested():
	case <-time.After(2 * time.Second):
		t.Fatal("POST /api/shutdown 后未触发关闭信号")
	}
}

func TestAPIConcurrentHTTP(t *testing.T) {
	ts := newTestHTTPServer(t)
	base := ts.createItem(t, "并发基线")

	const workers = 4
	const perWorker = 3

	var wg sync.WaitGroup
	errCh := make(chan error, workers*perWorker*2+8)

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				response, _, err := doTestRequest(ts.httpServer.Client(), ts.httpServer.URL, http.MethodPost, "/api/items",
					map[string]any{"subject": fmt.Sprintf("并发-%d-%d", worker, i)}, "application/json")
				if err != nil {
					errCh <- fmt.Errorf("创建请求：%w", err)
					continue
				}
				if response.StatusCode != http.StatusCreated {
					errCh <- fmt.Errorf("创建 status=%d", response.StatusCode)
				}
				response, _, err = doTestRequest(ts.httpServer.Client(), ts.httpServer.URL, http.MethodPost,
					"/api/items/"+base.ID+"/events", map[string]any{"text": fmt.Sprintf("进展-%d-%d", worker, i)}, "application/json")
				if err != nil {
					errCh <- fmt.Errorf("追加请求：%w", err)
					continue
				}
				if response.StatusCode != http.StatusCreated {
					errCh <- fmt.Errorf("追加 status=%d", response.StatusCode)
				}
			}
		}(worker)
	}

	for reader := 0; reader < 3; reader++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				response, _, err := doTestRequest(ts.httpServer.Client(), ts.httpServer.URL, http.MethodGet, "/api/state", nil, "")
				if err != nil {
					errCh <- fmt.Errorf("读取请求：%w", err)
					continue
				}
				if response.StatusCode != http.StatusOK {
					errCh <- fmt.Errorf("读取 status=%d", response.StatusCode)
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}

	state := decodeTestState(t, mustGetBody(t, ts, "/api/state"))
	if len(state.Items) != 1+workers*perWorker {
		t.Errorf("最终事项数 = %d", len(state.Items))
	}
	baseItem, found := findItemByID(state, base.ID)
	if !found {
		t.Fatal("找不到基线事项")
	}
	if len(baseItem.Events) != 1+workers*perWorker {
		t.Errorf("基线事件数 = %d", len(baseItem.Events))
	}

	raw, err := os.ReadFile(ts.dataPath)
	if err != nil {
		t.Fatalf("读数据文件：%v", err)
	}
	if _, err := decodeState(raw); err != nil {
		t.Fatalf("并发后数据文件损坏：%v", err)
	}
}

func mustGetBody(t *testing.T, ts *testHTTPServer, apiPath string) []byte {
	t.Helper()
	response, body := ts.do(t, http.MethodGet, apiPath, nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status = %d body=%s", apiPath, response.StatusCode, body)
	}
	return body
}

func TestAcquireListenerDetectsBlackboard(t *testing.T) {
	ts := newTestHTTPServer(t)
	parsed, err := url.Parse(ts.httpServer.URL)
	if err != nil {
		t.Fatalf("解析测试服务器地址：%v", err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatalf("解析端口：%v", err)
	}
	if !probeBlackboard(port) {
		t.Fatalf("probeBlackboard(%d) 未识别出 Blackboard", port)
	}

	listener, _, existingPort, err := acquireListener(port)
	if err != nil {
		t.Fatalf("acquireListener: %v", err)
	}
	if listener != nil {
		_ = listener.Close()
		t.Fatalf("发现已有 Blackboard 时不应获得新监听器")
	}
	if existingPort != port {
		t.Errorf("existingPort = %d，期望 %d", existingPort, port)
	}
}

func TestAcquireListenerSkipsNonBlackboard(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("占用测试端口：%v", err)
	}
	occupiedPort := listenerPort(listener)
	otherServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})}
	go func() {
		_ = otherServer.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = otherServer.Close()
	})

	acquired, port, existingPort, err := acquireListener(occupiedPort)
	if err != nil {
		t.Fatalf("acquireListener: %v", err)
	}
	if existingPort != 0 {
		_ = acquired.Close()
		t.Fatalf("非 Blackboard 服务不应被识别为 existingPort=%d", existingPort)
	}
	if acquired == nil {
		t.Fatal("应顺延端口并获得监听器")
	}
	defer acquired.Close()
	if port == occupiedPort {
		t.Errorf("应顺延到其他端口，仍得到 %d", port)
	}
}
