package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	appName      = "blackboard"
	appVersion   = "1.0.0"
	stateVersion = 1
	defaultPort  = 8790

	// 新建事项时若没有提供开始事件文本/关闭事件文本，使用这两个默认值。
	defaultStartText = "事项开始"
	defaultCloseText = "事项关闭"

	// 单个 JSON 请求体上限（1 MiB）。事项文本都不大，足够日常使用，也能避免内存被占满。
	maxRequestBody = 1 << 20
)

// State 是落盘的完整状态，也是 GET /api/state 的返回结构。
type State struct {
	Version int    `json:"version"`
	NextSeq int    `json:"nextSeq"`
	Items   []Item `json:"items"`
}

// Item 是一个长期跟踪事项。
// id 是事项内部 UUID；新建时用 UUIDv4。seq 只增不减、删除后不复用。
// ClosedAt 为 nil 表示仍在进行中；关闭时会把关闭事件追加到 Events 末尾。
type Item struct {
	ID        string   `json:"id"`
	Seq       int      `json:"seq"`
	Subject   string   `json:"subject"`
	Person    string   `json:"person"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
	ClosedAt  *string  `json:"closedAt"`
	Events    []Event  `json:"events"`
}

// Event 是事件链中的一条。Events[0] 是开始事件，关闭时最后一条是关闭事件。
type Event struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Timestamp string `json:"timestamp"`
}

var (
	errItemNotFound   = errors.New("事项不存在")
	errEventNotFound  = errors.New("事件不存在")
	errItemClosed     = errors.New("事项已关闭")
	errClosedNoAppend = errors.New("事项已关闭，不能追加进展")
	errItemNotClosed  = errors.New("事项尚未关闭")
)

// ValidationError 表示请求数据不合法，服务层统一映射为 HTTP 400。
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func validationErrorf(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

func nowRFC3339() string {
	return time.Now().Format(time.RFC3339)
}

// normalizeTimestamp 把客户端传来的时间规范成 RFC3339；空字符串视为“现在”。
func normalizeTimestamp(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nowRFC3339(), nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "", validationErrorf("时间格式无效：%q（需要 RFC3339，例如 2026-01-02T15:04:05+08:00）", raw)
	}
	return t.Format(time.RFC3339), nil
}

// loadTimestamp 用于校验已落盘数据中的时间字段，不允许空值。
func loadTimestamp(field, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("%s 为空", field)
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", fmt.Errorf("%s 不是 RFC3339 时间：%q", field, value)
	}
	return t.Format(time.RFC3339), nil
}

func emptyState() State {
	return State{Version: stateVersion, NextSeq: 1, Items: []Item{}}
}

// normalizeState 在启动/读盘时校验并整理状态：
//   - 校验 id / seq 唯一，事件非空，时间均为 RFC3339；
//   - 补齐 tags 空切片，避免 JSON 输出 null；
//   - nextSeq 至少为最大 seq + 1，避免 seq 被复用；
//   - 若关闭项的 closedAt 与末尾事件时间不一致，以末尾事件时间为准；
//   - 按 seq 升序排列。
func normalizeState(in State) (State, error) {
	if in.Version != stateVersion {
		return State{}, fmt.Errorf("不支持的数据版本 %d（仅支持 %d）", in.Version, stateVersion)
	}

	out := State{
		Version: stateVersion,
		NextSeq: in.NextSeq,
		Items:   make([]Item, 0, len(in.Items)),
	}
	if out.NextSeq < 1 {
		out.NextSeq = 1
	}

	itemIDs := make(map[string]struct{}, len(in.Items))
	eventIDs := make(map[string]struct{})
	seqs := make(map[int]struct{}, len(in.Items))
	nextSeqNeeded := 1

	for idx := range in.Items {
		it := in.Items[idx]

		if strings.TrimSpace(it.ID) == "" {
			return State{}, fmt.Errorf("第 %d 个事项缺少 id", idx+1)
		}
		if _, dup := itemIDs[it.ID]; dup {
			return State{}, fmt.Errorf("事项 id 重复：%s", it.ID)
		}
		itemIDs[it.ID] = struct{}{}

		if it.Seq <= 0 {
			return State{}, fmt.Errorf("事项 %s 的 seq 非法：%d", it.ID, it.Seq)
		}
		if _, dup := seqs[it.Seq]; dup {
			return State{}, fmt.Errorf("事项 seq 重复：%d", it.Seq)
		}
		seqs[it.Seq] = struct{}{}
		if it.Seq+1 > nextSeqNeeded {
			nextSeqNeeded = it.Seq + 1
		}

		if strings.TrimSpace(it.Subject) == "" {
			return State{}, fmt.Errorf("事项 %s 的 subject 为空", it.ID)
		}

		createdAt, err := loadTimestamp("createdAt", it.CreatedAt)
		if err != nil {
			return State{}, fmt.Errorf("事项 %s：%w", it.ID, err)
		}
		it.CreatedAt = createdAt

		updatedAt, err := loadTimestamp("updatedAt", it.UpdatedAt)
		if err != nil {
			return State{}, fmt.Errorf("事项 %s：%w", it.ID, err)
		}
		it.UpdatedAt = updatedAt

		if it.ClosedAt != nil {
			closedAt, err := loadTimestamp("closedAt", *it.ClosedAt)
			if err != nil {
				return State{}, fmt.Errorf("事项 %s：%w", it.ID, err)
			}
			it.ClosedAt = &closedAt
		}

		if it.Tags == nil {
			it.Tags = []string{}
		} else {
			tags := make([]string, len(it.Tags))
			copy(tags, it.Tags)
			it.Tags = tags
		}

		if len(it.Events) == 0 {
			return State{}, fmt.Errorf("事项 %s 没有任何事件", it.ID)
		}
		events := make([]Event, len(it.Events))
		for j := range it.Events {
			ev := it.Events[j]
			if strings.TrimSpace(ev.ID) == "" {
				return State{}, fmt.Errorf("事项 %s 的第 %d 个事件缺少 id", it.ID, j+1)
			}
			if _, dup := eventIDs[ev.ID]; dup {
				return State{}, fmt.Errorf("事件 id 重复：%s", ev.ID)
			}
			eventIDs[ev.ID] = struct{}{}
			if strings.TrimSpace(ev.Text) == "" {
				return State{}, fmt.Errorf("事项 %s 的第 %d 个事件内容为空", it.ID, j+1)
			}
			ts, err := loadTimestamp("事件时间", ev.Timestamp)
			if err != nil {
				return State{}, fmt.Errorf("事项 %s 的第 %d 个事件：%w", it.ID, j+1, err)
			}
			ev.Timestamp = ts
			events[j] = ev
		}
		it.Events = events

		// 关闭项的 closedAt 以末尾事件时间为准（编辑关闭事件时也靠这个规则同步）。
		if it.ClosedAt != nil {
			last := it.Events[len(it.Events)-1].Timestamp
			if *it.ClosedAt != last {
				v := last
				it.ClosedAt = &v
			}
		}

		out.Items = append(out.Items, it)
	}

	if out.NextSeq < nextSeqNeeded {
		out.NextSeq = nextSeqNeeded
	}

	sort.SliceStable(out.Items, func(i, j int) bool {
		return out.Items[i].Seq < out.Items[j].Seq
	})
	return out, nil
}

// clone 用于在锁外返回快照，避免调用方与 Store 共享底层切片。
func (st State) clone() State {
	out := State{
		Version: st.Version,
		NextSeq: st.NextSeq,
		Items:   make([]Item, len(st.Items)),
	}
	for i := range st.Items {
		out.Items[i] = st.Items[i].clone()
	}
	return out
}

func (it Item) clone() Item {
	cp := it
	cp.Tags = append([]string{}, it.Tags...)
	cp.Events = append([]Event{}, it.Events...)
	if it.ClosedAt != nil {
		v := *it.ClosedAt
		cp.ClosedAt = &v
	}
	return cp
}

// newUUIDv4 用 crypto/rand 生成标准 UUIDv4（不引入第三方库）。
func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("生成 UUID 失败：%w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// newUniqueUUID 生成当前状态内不重复的 UUID（碰撞概率极低，这里仍做重试兜底）。
func newUniqueUUID(used map[string]struct{}) (string, error) {
	for attempt := 0; attempt < 16; attempt++ {
		id, err := newUUIDv4()
		if err != nil {
			return "", err
		}
		if _, exists := used[id]; !exists {
			return id, nil
		}
	}
	return "", errors.New("无法生成唯一 UUID")
}

// collectIDs 收集事项与事件 id，供新建时检查碰撞。
func collectIDs(st State) map[string]struct{} {
	ids := make(map[string]struct{}, len(st.Items))
	for i := range st.Items {
		ids[st.Items[i].ID] = struct{}{}
		for j := range st.Items[i].Events {
			ids[st.Items[i].Events[j].ID] = struct{}{}
		}
	}
	return ids
}
