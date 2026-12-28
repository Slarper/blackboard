package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const backupSuffix = ".bak"

// Store 负责单 JSON 文件的持久化。
// 所有读写都经过互斥锁；写操作先在内存副本上完成，成功落盘后再替换内存状态，
// 因此持久化失败不会留下“内存改了、磁盘没改”的半截状态。
type Store struct {
	mu    sync.RWMutex
	path  string
	state State
}

// NewStore 打开数据文件：
//   - 文件存在：读取并校验；若损坏则尝试 .bak，仍失败则报错；
//   - 文件不存在：校验 seed 后“复制”为数据文件（首启原型迁移数据）；
//   - seedJSON 为空（仅测试使用）：创建空状态。
func NewStore(path string, seedJSON []byte) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("数据文件路径不能为空")
	}
	path = filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败：%w", err)
	}

	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		state, decodeErr := decodeState(raw)
		if decodeErr == nil {
			return &Store{path: path, state: state}, nil
		}

		// 主文件损坏：尝试上一版备份 .bak。
		backupPath := path + backupSuffix
		backupRaw, backupReadErr := os.ReadFile(backupPath)
		if backupReadErr == nil {
			backupState, backupDecodeErr := decodeState(backupRaw)
			if backupDecodeErr != nil {
				return nil, fmt.Errorf("数据文件损坏（%v），备份文件也无法使用（%v）", decodeErr, backupDecodeErr)
			}
			// 只用原子写恢复主文件；此时不要覆盖 .bak，因为 .bak 是唯一的好副本。
			if writeErr := writeFileAtomic(path, backupRaw); writeErr != nil {
				return nil, fmt.Errorf("数据文件损坏（%v），从备份恢复失败：%w", decodeErr, writeErr)
			}
			log.Printf("数据文件损坏（%v），已从 %s 恢复", decodeErr, backupPath)
			return &Store{path: path, state: backupState}, nil
		}
		if errors.Is(backupReadErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("数据文件损坏且没有可用备份：%w", decodeErr)
		}
		return nil, fmt.Errorf("数据文件损坏（%v），读取备份失败：%w", decodeErr, backupReadErr)

	case errors.Is(err, fs.ErrNotExist):
		// 首启：把内嵌 seed JSON 写成数据文件。
		if len(seedJSON) == 0 {
			state := emptyState()
			data, marshalErr := marshalState(state)
			if marshalErr != nil {
				return nil, marshalErr
			}
			if writeErr := writeFileAtomic(path, data); writeErr != nil {
				return nil, fmt.Errorf("写入初始数据文件失败：%w", writeErr)
			}
			return &Store{path: path, state: state}, nil
		}
		seedState, seedErr := decodeState(seedJSON)
		if seedErr != nil {
			return nil, fmt.Errorf("内嵌 seed 数据无效：%w", seedErr)
		}
		if writeErr := writeFileAtomic(path, seedJSON); writeErr != nil {
			return nil, fmt.Errorf("写入 seed 数据文件失败：%w", writeErr)
		}
		log.Printf("首次启动：已将内嵌 seed 数据写入 %s（%d 条事项）", path, len(seedState.Items))
		return &Store{path: path, state: seedState}, nil

	default:
		return nil, fmt.Errorf("读取数据文件失败：%w", err)
	}
}

func decodeState(raw []byte) (State, error) {
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("JSON 解析失败：%w", err)
	}
	return normalizeState(st)
}

func marshalState(st State) ([]byte, error) {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化状态失败：%w", err)
	}
	return append(raw, '\n'), nil
}

// persistLocked 在持有写锁时把状态写入磁盘：先保留上一版 .bak，再原子替换主文件。
func (s *Store) persistLocked(st State) error {
	raw, err := marshalState(st)
	if err != nil {
		return err
	}
	return writeStateWithBackup(s.path, raw)
}

// writeStateWithBackup 先写 .bak（上一版），再写主文件。两者都使用临时文件 + rename。
func writeStateWithBackup(path string, data []byte) error {
	old, err := os.ReadFile(path)
	switch {
	case err == nil:
		if backupErr := writeFileAtomic(path+backupSuffix, old); backupErr != nil {
			return fmt.Errorf("写入 .bak 失败：%w", backupErr)
		}
	case errors.Is(err, fs.ErrNotExist):
		// 没有上一版，不需要备份。
	default:
		return fmt.Errorf("读取旧数据用于备份失败：%w", err)
	}
	if err := writeFileAtomic(path, data); err != nil {
		return fmt.Errorf("写入数据文件失败：%w", err)
	}
	return nil
}

// writeFileAtomic 把 data 写到同目录临时文件，fsync 后 rename 覆盖目标。
// 这样即使写到一半断电，也只会留下旧文件或临时文件，不会出现半截 JSON。
func writeFileAtomic(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".blackboard-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败：%w", err)
	}
	tmpName := f.Name()
	defer func() {
		if f != nil {
			_ = f.Close()
		}
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("写临时文件失败：%w", err)
	}
	if err = f.Sync(); err != nil {
		return fmt.Errorf("同步临时文件失败：%w", err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败：%w", err)
	}
	f = nil
	if err = os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("设置临时文件权限失败：%w", err)
	}
	if err = os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("替换数据文件失败：%w", err)
	}
	// 目录 fsync 是额外保障，部分文件系统/Windows 不支持，失败时忽略。
	if d, openErr := os.Open(dir); openErr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// Snapshot 返回状态深拷贝。调用方可以随意修改返回值，不会影响 Store。
func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.clone()
}

// CreateItem 新建事项，并在事件链首位放入开始事件。
func (s *Store) CreateItem(subject, person, startText, startTimestamp string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	subject = strings.TrimSpace(subject)
	if subject == "" {
		return Item{}, &ValidationError{Message: "主题不能为空"}
	}
	person = strings.TrimSpace(person)
	startText = strings.TrimSpace(startText)
	if startText == "" {
		startText = defaultStartText
	}
	timestamp, err := normalizeTimestamp(startTimestamp)
	if err != nil {
		return Item{}, err
	}

	next := s.state.clone()
	used := collectIDs(next)

	itemID, err := newUniqueUUID(used)
	if err != nil {
		return Item{}, err
	}
	used[itemID] = struct{}{}
	eventID, err := newUniqueUUID(used)
	if err != nil {
		return Item{}, err
	}

	now := nowRFC3339()
	item := Item{
		ID:        itemID,
		Seq:       next.NextSeq,
		Subject:   subject,
		Person:    person,
		Tags:      []string{},
		CreatedAt: now,
		UpdatedAt: now,
		ClosedAt:  nil,
		Events: []Event{
			{ID: eventID, Text: startText, Timestamp: timestamp},
		},
	}
	next.Items = append(next.Items, item)
	next.NextSeq++

	if err := s.persistLocked(next); err != nil {
		return Item{}, err
	}
	s.state = next
	return item.clone(), nil
}

// UpdateItem 局部修改主题/人员。person 允许改成空字符串；subject 不可为空。
func (s *Store) UpdateItem(id string, subject, person *string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.state.clone()
	idx := findItemIndex(next, id)
	if idx < 0 {
		return Item{}, errItemNotFound
	}
	if subject == nil && person == nil {
		return next.Items[idx].clone(), nil
	}

	item := &next.Items[idx]
	if subject != nil {
		v := strings.TrimSpace(*subject)
		if v == "" {
			return Item{}, &ValidationError{Message: "主题不能为空"}
		}
		item.Subject = v
	}
	if person != nil {
		item.Person = strings.TrimSpace(*person)
	}
	item.UpdatedAt = nowRFC3339()

	if err := s.persistLocked(next); err != nil {
		return Item{}, err
	}
	s.state = next
	return item.clone(), nil
}

// AddEvent 在事件链末尾追加一条进展。关闭项不允许追加。
func (s *Store) AddEvent(itemID, text, timestamp string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.state.clone()
	idx := findItemIndex(next, itemID)
	if idx < 0 {
		return Item{}, errItemNotFound
	}
	item := &next.Items[idx]
	if item.ClosedAt != nil {
		return Item{}, errClosedNoAppend
	}

	text = strings.TrimSpace(text)
	if text == "" {
		return Item{}, &ValidationError{Message: "事件内容不能为空"}
	}
	ts, err := normalizeTimestamp(timestamp)
	if err != nil {
		return Item{}, err
	}

	used := collectIDs(next)
	eventID, err := newUniqueUUID(used)
	if err != nil {
		return Item{}, err
	}
	item.Events = append(item.Events, Event{ID: eventID, Text: text, Timestamp: ts})
	item.UpdatedAt = nowRFC3339()

	if err := s.persistLocked(next); err != nil {
		return Item{}, err
	}
	s.state = next
	return item.clone(), nil
}

// CloseItem 关闭事项：在事件链末尾追加关闭事件，并把 closedAt 设为该事件时间。
func (s *Store) CloseItem(itemID, text, timestamp string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.state.clone()
	idx := findItemIndex(next, itemID)
	if idx < 0 {
		return Item{}, errItemNotFound
	}
	item := &next.Items[idx]
	if item.ClosedAt != nil {
		return Item{}, errItemClosed
	}

	text = strings.TrimSpace(text)
	if text == "" {
		text = defaultCloseText
	}
	ts, err := normalizeTimestamp(timestamp)
	if err != nil {
		return Item{}, err
	}

	used := collectIDs(next)
	eventID, err := newUniqueUUID(used)
	if err != nil {
		return Item{}, err
	}
	item.Events = append(item.Events, Event{ID: eventID, Text: text, Timestamp: ts})
	closedAt := ts
	item.ClosedAt = &closedAt
	item.UpdatedAt = nowRFC3339()

	if err := s.persistLocked(next); err != nil {
		return Item{}, err
	}
	s.state = next
	return item.clone(), nil
}

// ReopenItem 撤销关闭：删除末尾的关闭事件并清空 closedAt，用于纠正误关闭。
// 只有已关闭的事项可用。
func (s *Store) ReopenItem(itemID string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.state.clone()
	idx := findItemIndex(next, itemID)
	if idx < 0 {
		return Item{}, errItemNotFound
	}
	item := &next.Items[idx]
	if item.ClosedAt == nil {
		return Item{}, errItemNotClosed
	}
	// 正常数据里关闭项至少有“开始事件 + 关闭事件”两条；保护一下，避免重开出无事件事项。
	if len(item.Events) < 2 {
		return Item{}, &ValidationError{Message: "事项缺少可移除的关闭事件"}
	}

	item.Events = item.Events[:len(item.Events)-1]
	item.ClosedAt = nil
	item.UpdatedAt = nowRFC3339()

	if err := s.persistLocked(next); err != nil {
		return Item{}, err
	}
	s.state = next
	return item.clone(), nil
}

// UpdateEvent 局部修改事件文本/时间。若编辑的是关闭项的末尾事件，
// 同时把 closedAt 同步为该事件的新时间。
func (s *Store) UpdateEvent(itemID, eventID string, text, timestamp *string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.state.clone()
	idx := findItemIndex(next, itemID)
	if idx < 0 {
		return Item{}, errItemNotFound
	}
	item := &next.Items[idx]

	eventIdx := -1
	for i := range item.Events {
		if item.Events[i].ID == eventID {
			eventIdx = i
			break
		}
	}
	if eventIdx < 0 {
		return Item{}, errEventNotFound
	}
	if text == nil && timestamp == nil {
		return item.clone(), nil
	}

	if text != nil {
		v := strings.TrimSpace(*text)
		if v == "" {
			return Item{}, &ValidationError{Message: "事件内容不能为空"}
		}
		item.Events[eventIdx].Text = v
	}
	if timestamp != nil {
		ts, err := normalizeTimestamp(*timestamp)
		if err != nil {
			return Item{}, err
		}
		item.Events[eventIdx].Timestamp = ts
	}
	if item.ClosedAt != nil && eventIdx == len(item.Events)-1 {
		ts := item.Events[eventIdx].Timestamp
		item.ClosedAt = &ts
	}
	item.UpdatedAt = nowRFC3339()

	if err := s.persistLocked(next); err != nil {
		return Item{}, err
	}
	s.state = next
	return item.clone(), nil
}

// DeleteItem 删除事项；seq 不回收。
func (s *Store) DeleteItem(itemID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.state.clone()
	idx := findItemIndex(next, itemID)
	if idx < 0 {
		return errItemNotFound
	}
	next.Items = append(next.Items[:idx], next.Items[idx+1:]...)

	if err := s.persistLocked(next); err != nil {
		return err
	}
	s.state = next
	return nil
}

func findItemIndex(st State, id string) int {
	for i := range st.Items {
		if st.Items[i].ID == id {
			return i
		}
	}
	return -1
}
