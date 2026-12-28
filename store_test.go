package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	uuidPattern   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blackboard.json")
	store, err := NewStore(path, nil)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func assertUUIDv4(t *testing.T, value string) {
	t.Helper()
	if !uuidV4Pattern.MatchString(value) {
		t.Errorf("不是标准 UUIDv4：%q", value)
	}
}

func assertRFC3339(t *testing.T, value string) {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("时间 %q 不是 RFC3339：%v", value, err)
	}
	if parsed.Format(time.RFC3339) != value {
		t.Errorf("时间未规范为 RFC3339：%q", value)
	}
}

func assertValidationError(t *testing.T, err error) {
	t.Helper()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("期望 ValidationError，实际：%v", err)
	}
}

func strPtr(value string) *string { return &value }

func TestStoreCreateItem(t *testing.T) {
	store := newTestStore(t)

	item, err := store.CreateItem("  测试主题  ", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	if item.Subject != "测试主题" {
		t.Errorf("subject = %q", item.Subject)
	}
	if item.Person != "" {
		t.Errorf("person 应为空串，实际 %q", item.Person)
	}
	if item.Seq != 1 {
		t.Errorf("seq = %d，期望 1", item.Seq)
	}
	if item.Tags == nil || len(item.Tags) != 0 {
		t.Errorf("tags 应为空数组，实际 %#v", item.Tags)
	}
	if item.ClosedAt != nil {
		t.Errorf("closedAt 应为 nil，实际 %q", *item.ClosedAt)
	}
	if len(item.Events) != 1 {
		t.Fatalf("events 数量 = %d，期望 1", len(item.Events))
	}
	if item.Events[0].Text != defaultStartText {
		t.Errorf("开始事件文本 = %q，期望默认 %q", item.Events[0].Text, defaultStartText)
	}
	assertUUIDv4(t, item.ID)
	assertUUIDv4(t, item.Events[0].ID)
	assertRFC3339(t, item.CreatedAt)
	assertRFC3339(t, item.UpdatedAt)
	assertRFC3339(t, item.Events[0].Timestamp)

	state := store.Snapshot()
	if state.Version != 1 || state.NextSeq != 2 || len(state.Items) != 1 {
		t.Errorf("状态异常：version=%d nextSeq=%d items=%d", state.Version, state.NextSeq, len(state.Items))
	}

	// 落盘内容应包含 null closedAt 和 [] tags，而不是省略字段。
	raw, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatalf("读数据文件：%v", err)
	}
	if !bytes.Contains(raw, []byte(`"closedAt": null`)) {
		t.Errorf("数据文件缺少 null closedAt：%s", raw)
	}
	if !bytes.Contains(raw, []byte(`"tags": []`)) {
		t.Errorf("数据文件缺少空 tags 数组：%s", raw)
	}
	var onDisk State
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("数据文件不是合法 JSON：%v", err)
	}
	if len(onDisk.Items) != 1 || onDisk.NextSeq != 2 {
		t.Errorf("落盘状态异常：%+v", onDisk)
	}

	second, err := store.CreateItem("事项B", " 张三 ", "  开工  ", "2026-01-02T03:04:05+08:00")
	if err != nil {
		t.Fatalf("CreateItem 第二条：%v", err)
	}
	if second.Seq != 2 {
		t.Errorf("第二条 seq = %d", second.Seq)
	}
	if second.Person != "张三" {
		t.Errorf("person 未 trim：%q", second.Person)
	}
	if second.Events[0].Text != "开工" {
		t.Errorf("开始事件文本未 trim：%q", second.Events[0].Text)
	}
	if second.Events[0].Timestamp != "2026-01-02T03:04:05+08:00" {
		t.Errorf("开始时间被改动：%q", second.Events[0].Timestamp)
	}
	if store.Snapshot().NextSeq != 3 {
		t.Errorf("nextSeq 应为 3")
	}
}

func TestStoreCreateItemInvalid(t *testing.T) {
	store := newTestStore(t)

	if _, err := store.CreateItem("   ", "", "", ""); err != nil {
		assertValidationError(t, err)
	} else {
		t.Fatal("空主题应返回 ValidationError")
	}
	if _, err := store.CreateItem("主题", "", "", "不是时间"); err != nil {
		assertValidationError(t, err)
	} else {
		t.Fatal("非法时间应返回 ValidationError")
	}
	if state := store.Snapshot(); len(state.Items) != 0 || state.NextSeq != 1 {
		t.Errorf("非法输入不应改变状态：%+v", state)
	}
}

func TestStoreUpdateItem(t *testing.T) {
	store := newTestStore(t)
	item, err := store.CreateItem("原主题", "原人员", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	updated, err := store.UpdateItem(item.ID, strPtr("新主题"), strPtr("新人员"))
	if err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	if updated.Subject != "新主题" || updated.Person != "新人员" {
		t.Errorf("update 结果：subject=%q person=%q", updated.Subject, updated.Person)
	}

	updated, err = store.UpdateItem(item.ID, nil, strPtr(""))
	if err != nil {
		t.Fatalf("清空 person：%v", err)
	}
	if updated.Person != "" {
		t.Errorf("person 应允许空串，实际 %q", updated.Person)
	}
	if updated.Subject != "新主题" {
		t.Errorf("只改 person 不应影响 subject：%q", updated.Subject)
	}

	if _, err := store.UpdateItem(item.ID, strPtr("   "), nil); err != nil {
		assertValidationError(t, err)
	} else {
		t.Fatal("空 subject 应返回 ValidationError")
	}
	if got, _ := store.UpdateItem(item.ID, nil, nil); got.Subject != "新主题" || got.Person != "" {
		t.Errorf("空 body 不应修改字段：%+v", got)
	}
	if _, err := store.UpdateItem("不存在的事项", strPtr("x"), nil); !errors.Is(err, errItemNotFound) {
		t.Errorf("未知事项应返回 errItemNotFound，实际 %v", err)
	}
}

func TestStoreAddEvent(t *testing.T) {
	store := newTestStore(t)
	item, err := store.CreateItem("事项", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	updated, err := store.AddEvent(item.ID, "  第一条进展  ", "2026-02-03T04:05:06+08:00")
	if err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if len(updated.Events) != 2 {
		t.Fatalf("events 数量 = %d", len(updated.Events))
	}
	if updated.Events[1].Text != "第一条进展" {
		t.Errorf("进展文本未 trim：%q", updated.Events[1].Text)
	}
	if updated.Events[1].Timestamp != "2026-02-03T04:05:06+08:00" {
		t.Errorf("进展时间 = %q", updated.Events[1].Timestamp)
	}
	assertUUIDv4(t, updated.Events[1].ID)

	updated, err = store.AddEvent(item.ID, "第二条进展", "")
	if err != nil {
		t.Fatalf("AddEvent 默认时间：%v", err)
	}
	assertRFC3339(t, updated.Events[2].Timestamp)

	if _, err := store.AddEvent(item.ID, "   ", ""); err != nil {
		assertValidationError(t, err)
	} else {
		t.Fatal("空事件文本应返回 ValidationError")
	}
	if _, err := store.AddEvent("不存在的事项", "进展", ""); !errors.Is(err, errItemNotFound) {
		t.Errorf("未知事项应返回 errItemNotFound，实际 %v", err)
	}
}

func TestStoreCloseAddEventConflictAndReopen(t *testing.T) {
	store := newTestStore(t)
	item, err := store.CreateItem("待关闭事项", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	startEventID := item.Events[0].ID

	closed, err := store.CloseItem(item.ID, "  处理完毕  ", "2026-03-04T05:06:07+08:00")
	if err != nil {
		t.Fatalf("CloseItem: %v", err)
	}
	if closed.ClosedAt == nil || *closed.ClosedAt != "2026-03-04T05:06:07+08:00" {
		t.Errorf("closedAt = %v", closed.ClosedAt)
	}
	if len(closed.Events) != 2 {
		t.Fatalf("关闭后 events 数量 = %d", len(closed.Events))
	}
	closeEvent := closed.Events[len(closed.Events)-1]
	if closeEvent.Text != "处理完毕" {
		t.Errorf("关闭事件文本 = %q", closeEvent.Text)
	}
	if closeEvent.Timestamp != *closed.ClosedAt {
		t.Errorf("closedAt 应等于关闭事件时间：%q vs %q", *closed.ClosedAt, closeEvent.Timestamp)
	}
	assertUUIDv4(t, closeEvent.ID)
	closeEventID := closeEvent.ID

	if _, err := store.CloseItem(item.ID, "重复关闭", ""); !errors.Is(err, errItemClosed) {
		t.Errorf("重复关闭应返回 errItemClosed，实际 %v", err)
	}
	if _, err := store.AddEvent(item.ID, "关闭后追加", ""); !errors.Is(err, errClosedNoAppend) {
		t.Errorf("关闭后追加应返回 errClosedNoAppend，实际 %v", err)
	}

	reopened, err := store.ReopenItem(item.ID)
	if err != nil {
		t.Fatalf("ReopenItem: %v", err)
	}
	if reopened.ClosedAt != nil {
		t.Errorf("重开后 closedAt 应为 nil")
	}
	if len(reopened.Events) != 1 || reopened.Events[0].ID != startEventID {
		t.Errorf("重开后应移除末尾关闭事件且保留开始事件，实际 %+v", reopened.Events)
	}
	if reopened.Events[0].ID == closeEventID {
		t.Errorf("关闭事件未被移除")
	}
	if _, err := store.ReopenItem(item.ID); !errors.Is(err, errItemNotClosed) {
		t.Errorf("打开状态重开应返回 errItemNotClosed，实际 %v", err)
	}

	// 默认关闭文本
	closedAgain, err := store.CloseItem(item.ID, "  ", "")
	if err != nil {
		t.Fatalf("再次关闭：%v", err)
	}
	last := closedAgain.Events[len(closedAgain.Events)-1]
	if last.Text != defaultCloseText {
		t.Errorf("关闭默认文本 = %q，期望 %q", last.Text, defaultCloseText)
	}
	if closedAgain.ClosedAt == nil || *closedAgain.ClosedAt != last.Timestamp {
		t.Errorf("默认关闭时间未同步 closedAt")
	}
	assertRFC3339(t, last.Timestamp)
}

func TestStoreUpdateEventSyncsClosedAt(t *testing.T) {
	store := newTestStore(t)
	item, err := store.CreateItem("关闭事件编辑", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	item, err = store.CloseItem(item.ID, "关闭", "2026-03-04T05:06:07+08:00")
	if err != nil {
		t.Fatalf("CloseItem: %v", err)
	}
	closeEventID := item.Events[len(item.Events)-1].ID

	updated, err := store.UpdateEvent(item.ID, closeEventID, strPtr(" 修正关闭说明 "), strPtr("2026-04-05T06:07:08+08:00"))
	if err != nil {
		t.Fatalf("UpdateEvent: %v", err)
	}
	last := updated.Events[len(updated.Events)-1]
	if last.Text != "修正关闭说明" || last.Timestamp != "2026-04-05T06:07:08+08:00" {
		t.Errorf("关闭事件未更新：%+v", last)
	}
	if updated.ClosedAt == nil || *updated.ClosedAt != "2026-04-05T06:07:08+08:00" {
		t.Errorf("closedAt 未同步：%v", updated.ClosedAt)
	}

	// 只改文本时 closedAt 保持
	updated, err = store.UpdateEvent(item.ID, closeEventID, strPtr("再次修正"), nil)
	if err != nil {
		t.Fatalf("UpdateEvent 文本：%v", err)
	}
	if updated.ClosedAt == nil || *updated.ClosedAt != "2026-04-05T06:07:08+08:00" {
		t.Errorf("只改文本不应改变 closedAt：%v", updated.ClosedAt)
	}

	// 改开始事件时间不应影响 closedAt
	startEventID := updated.Events[0].ID
	updated, err = store.UpdateEvent(item.ID, startEventID, nil, strPtr("2026-04-06T06:07:08+08:00"))
	if err != nil {
		t.Fatalf("UpdateEvent 开始事件：%v", err)
	}
	if updated.ClosedAt == nil || *updated.ClosedAt != "2026-04-05T06:07:08+08:00" {
		t.Errorf("非末尾事件不应同步 closedAt：%v", updated.ClosedAt)
	}
	if updated.Events[0].Timestamp != "2026-04-06T06:07:08+08:00" {
		t.Errorf("开始事件时间未更新：%q", updated.Events[0].Timestamp)
	}

	if _, err := store.UpdateEvent(item.ID, closeEventID, strPtr("  "), nil); err != nil {
		assertValidationError(t, err)
	} else {
		t.Fatal("空事件文本应返回 ValidationError")
	}
	if _, err := store.UpdateEvent(item.ID, closeEventID, nil, strPtr("bad")); err != nil {
		assertValidationError(t, err)
	} else {
		t.Fatal("非法时间应返回 ValidationError")
	}
	if _, err := store.UpdateEvent(item.ID, "不存在的事件", strPtr("x"), nil); !errors.Is(err, errEventNotFound) {
		t.Errorf("未知事件应返回 errEventNotFound，实际 %v", err)
	}
	if _, err := store.UpdateEvent("不存在的事项", closeEventID, strPtr("x"), nil); !errors.Is(err, errItemNotFound) {
		t.Errorf("未知事项应返回 errItemNotFound，实际 %v", err)
	}
}

func TestStoreDeleteItemKeepsSeq(t *testing.T) {
	store := newTestStore(t)
	first, err := store.CreateItem("一", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	second, err := store.CreateItem("二", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	if err := store.DeleteItem(first.ID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if err := store.DeleteItem(first.ID); !errors.Is(err, errItemNotFound) {
		t.Errorf("重复删除应返回 errItemNotFound，实际 %v", err)
	}

	state := store.Snapshot()
	if len(state.Items) != 1 || state.Items[0].ID != second.ID || state.NextSeq != 3 {
		t.Errorf("删除后状态异常：items=%d nextSeq=%d", len(state.Items), state.NextSeq)
	}

	third, err := store.CreateItem("三", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem 第三个：%v", err)
	}
	if third.Seq != 3 {
		t.Errorf("删除后 seq 被复用：新 seq=%d，nextSeq=%d", third.Seq, state.NextSeq)
	}
	state = store.Snapshot()
	if len(state.Items) != 2 || state.Items[0].Seq != 2 || state.Items[1].Seq != 3 {
		t.Errorf("items 未按 seq 升序：%+v", state.Items)
	}

	// 重新打开 Store，确认删除已持久化。
	reloaded, err := NewStore(store.path, nil)
	if err != nil {
		t.Fatalf("重新加载：%v", err)
	}
	reloadedState := reloaded.Snapshot()
	if len(reloadedState.Items) != 2 || reloadedState.NextSeq != 4 {
		t.Errorf("重载后状态异常：items=%d nextSeq=%d", len(reloadedState.Items), reloadedState.NextSeq)
	}
}

func TestSeedFirstStartCopiesEmbeddedSeed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blackboard.json")
	store, err := NewStore(path, seedEmbed)
	if err != nil {
		t.Fatalf("用内嵌 seed 首次启动：%v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读数据文件：%v", err)
	}
	if !bytes.Equal(raw, seedEmbed) {
		t.Fatalf("首启数据文件应与内嵌 seed 完全一致（seed=%d 字节，文件=%d 字节）", len(seedEmbed), len(raw))
	}

	state := store.Snapshot()
	if len(state.Items) == 0 {
		t.Fatal("seed 首启后 items 为空")
	}
	if state.Version != stateVersion {
		t.Errorf("version = %d", state.Version)
	}
	for i := range state.Items {
		item := state.Items[i]
		if !uuidPattern.MatchString(item.ID) {
			t.Errorf("seed 事项 id 不是 UUID：%q", item.ID)
		}
		for _, event := range item.Events {
			if !uuidPattern.MatchString(event.ID) {
				t.Errorf("seed 事件 id 不是 UUID：%q", event.ID)
			}
		}
		if item.ClosedAt != nil && *item.ClosedAt != item.Events[len(item.Events)-1].Timestamp {
			t.Errorf("seed 事项 %s 的 closedAt 与末尾事件不一致", item.ID)
		}
	}

	// 第一次写入会用 seed 版本保留 .bak。
	nextSeq := state.NextSeq
	created, err := store.CreateItem("seed 之后的新事项", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	if created.Seq != nextSeq {
		t.Errorf("新事项 seq = %d，期望 %d", created.Seq, nextSeq)
	}
	backupRaw, err := os.ReadFile(path + backupSuffix)
	if err != nil {
		t.Fatalf("读 .bak：%v", err)
	}
	if !bytes.Equal(backupRaw, seedEmbed) {
		t.Errorf(".bak 应保存首启时的 seed 版本")
	}
}

func TestSeedInvalidDoesNotCreateDataFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blackboard.json")
	if _, err := NewStore(path, []byte("{not json")); err == nil {
		t.Fatal("非法 seed 应报错")
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("非法 seed 不应写出数据文件：%v", statErr)
	}
}

func TestStoreNormalizesSeedState(t *testing.T) {
	// 故意写入乱序、nextSeq 偏低、tags 为 null 的状态，验证读盘时会被整理。
	raw := []byte(`{
  "version": 1,
  "nextSeq": 1,
  "items": [
    {
      "id": "00000000-0000-4000-8000-000000000002",
      "seq": 2,
      "subject": "第二条",
      "person": "",
      "tags": null,
      "createdAt": "2026-01-01T00:00:00+08:00",
      "updatedAt": "2026-01-01T00:00:00+08:00",
      "closedAt": null,
      "events": [
        {"id": "00000000-0000-4000-8000-000000000012", "text": "开始", "timestamp": "2026-01-01T00:00:00+08:00"}
      ]
    },
    {
      "id": "00000000-0000-4000-8000-000000000001",
      "seq": 1,
      "subject": "第一条",
      "person": "",
      "tags": [],
      "createdAt": "2026-01-01T00:00:00+08:00",
      "updatedAt": "2026-01-01T00:00:00+08:00",
      "closedAt": null,
      "events": [
        {"id": "00000000-0000-4000-8000-000000000011", "text": "开始", "timestamp": "2026-01-01T00:00:00+08:00"}
      ]
    }
  ]
}`)
	path := filepath.Join(t.TempDir(), "blackboard.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("写测试数据：%v", err)
	}
	store, err := NewStore(path, []byte(`{"version":1,"nextSeq":1,"items":[]}`))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	state := store.Snapshot()
	if len(state.Items) != 2 || state.Items[0].Seq != 1 || state.Items[1].Seq != 2 {
		t.Errorf("读盘后未按 seq 排序：%+v", state.Items)
	}
	if state.NextSeq != 3 {
		t.Errorf("nextSeq 应被抬到 3，实际 %d", state.NextSeq)
	}
	if state.Items[1].Tags == nil {
		t.Errorf("tags 应补成空数组而不是 nil")
	}
}

func TestStoreRecoversFromBackup(t *testing.T) {
	store := newTestStore(t)
	if _, err := store.CreateItem("一", "", "", ""); err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	if _, err := store.CreateItem("二", "", "", ""); err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	// 此时 .bak 应是“只有第一条”的上一版。
	var backup State
	backupRaw, err := os.ReadFile(store.path + backupSuffix)
	if err != nil {
		t.Fatalf("读 .bak：%v", err)
	}
	if err := json.Unmarshal(backupRaw, &backup); err != nil {
		t.Fatalf(".bak 不是合法 JSON：%v", err)
	}
	if len(backup.Items) != 1 {
		t.Fatalf(".bak 应保留上一版（1 条），实际 %d", len(backup.Items))
	}

	if err := os.WriteFile(store.path, []byte("{broken json"), 0o644); err != nil {
		t.Fatalf("破坏主文件：%v", err)
	}
	recovered, err := NewStore(store.path, nil)
	if err != nil {
		t.Fatalf("主文件损坏时应从 .bak 恢复：%v", err)
	}
	if got := len(recovered.Snapshot().Items); got != 1 {
		t.Errorf("恢复后 items = %d，期望 1", got)
	}
	restored, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatalf("读恢复后的主文件：%v", err)
	}
	var restoredState State
	if err := json.Unmarshal(restored, &restoredState); err != nil {
		t.Errorf("恢复后的主文件不是合法 JSON：%v", err)
	}

	// 主文件与 .bak 都坏掉时必须报错。
	if err := os.WriteFile(store.path, []byte("bad"), 0o644); err != nil {
		t.Fatalf("破坏主文件：%v", err)
	}
	if err := os.WriteFile(store.path+backupSuffix, []byte("bad"), 0o644); err != nil {
		t.Fatalf("破坏 .bak：%v", err)
	}
	if _, err := NewStore(store.path, nil); err == nil {
		t.Fatal("主文件与备份都损坏时应报错")
	}
}

func TestStoreConcurrentReadWriteKeepsJSONValid(t *testing.T) {
	store := newTestStore(t)
	base, err := store.CreateItem("并发基线", "", "", "")
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	const workers = 6
	const perWorker = 5

	var wg sync.WaitGroup
	errCh := make(chan error, workers*perWorker*2+1)

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				if _, err := store.CreateItem(fmt.Sprintf("并发-%d-%d", worker, i), "", "", ""); err != nil {
					errCh <- fmt.Errorf("CreateItem: %w", err)
				}
				if _, err := store.AddEvent(base.ID, fmt.Sprintf("进展-%d-%d", worker, i), ""); err != nil {
					errCh <- fmt.Errorf("AddEvent: %w", err)
				}
			}
		}(worker)
	}

	// 并发读者：与写操作交错执行 Snapshot。
	for reader := 0; reader < 4; reader++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				_ = store.Snapshot()
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("并发操作出错：%v", err)
	}

	final := store.Snapshot()
	if len(final.Items) != 1+workers*perWorker {
		t.Errorf("最终 items = %d，期望 %d", len(final.Items), 1+workers*perWorker)
	}
	baseItem, found := findItemByID(final, base.ID)
	if !found {
		t.Fatalf("找不到基线事项")
	}
	if len(baseItem.Events) != 1+workers*perWorker {
		t.Errorf("基线事项事件数 = %d，期望 %d", len(baseItem.Events), 1+workers*perWorker)
	}

	// 主文件与 .bak 都必须是完整、可校验的 JSON。
	for _, filePath := range []string{store.path, store.path + backupSuffix} {
		raw, err := os.ReadFile(filePath)
		if err != nil {
			t.Fatalf("读 %s：%v", filePath, err)
		}
		if _, err := decodeState(raw); err != nil {
			t.Fatalf("%s 损坏：%v", filePath, err)
		}
	}

	// 不应遗留临时文件。
	entries, err := os.ReadDir(filepath.Dir(store.path))
	if err != nil {
		t.Fatalf("读目录：%v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".blackboard-") {
			t.Errorf("遗留临时文件：%s", entry.Name())
		}
	}
}

func findItemByID(state State, id string) (Item, bool) {
	for i := range state.Items {
		if state.Items[i].ID == id {
			return state.Items[i], true
		}
	}
	return Item{}, false
}
