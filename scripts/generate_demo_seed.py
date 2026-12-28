#!/usr/bin/env python3
"""Generate the fully synthetic demo seed used by Blackboard.

This script is self-contained: it never reads the original prototype workbook,
the real seed, or any other personal data. All people, subjects, timestamps and
UUIDs are invented here so that the public repository ships only demo data.

Run from anywhere:

    python3 scripts/generate_demo_seed.py
"""

from __future__ import annotations

import json
import uuid
from datetime import datetime
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "seed" / "blackboard.seed.json"

# Deterministic UUIDv5 namespace, so re-running the script yields identical IDs.
DEMO_NAMESPACE = uuid.uuid5(uuid.NAMESPACE_URL, "blackboard-synthetic-demo-seed")

# 8 open items (seq 1-8) and 4 closed items (seq 9-12). The last event of a
# closed item is its close event, and closedAt equals that event's timestamp.
DEMO_ITEMS = [
    {
        "subject": "整理年度培训计划",
        "person": "示例用户A",
        "closed": False,
        "events": [
            ("建立年度培训计划初稿", "2026-01-05T09:00:00+08:00"),
            ("收集各部门培训需求", "2026-01-12T14:30:00+08:00"),
            ("汇总需求并调整课程主题", "2026-01-20T10:15:00+08:00"),
        ],
    },
    {
        "subject": "会议室设备报修",
        "person": "示例用户B",
        "closed": False,
        "events": [
            ("提交会议室投影设备报修单", "2026-01-06T10:00:00+08:00"),
            ("确认设备故障原因", "2026-01-08T15:20:00+08:00"),
        ],
    },
    {
        "subject": "更新采购清单",
        "person": "示例用户C",
        "closed": False,
        "events": [
            ("发起采购清单更新", "2026-01-07T08:30:00+08:00"),
            ("补充耗材与清洁用品条目", "2026-01-15T11:00:00+08:00"),
        ],
    },
    {
        "subject": "梳理供应商联系表",
        "person": "示例用户A",
        "closed": False,
        "events": [
            ("整理供应商联系表", "2026-01-09T13:00:00+08:00"),
            ("核对联系方式与响应时间", "2026-01-18T09:45:00+08:00"),
        ],
    },
    {
        "subject": "修订档案归档规范",
        "person": "示例用户D",
        "closed": False,
        "events": [
            ("起草档案归档规范修订稿", "2026-01-12T09:00:00+08:00"),
            ("收集归档目录调整意见", "2026-01-19T16:10:00+08:00"),
        ],
    },
    {
        "subject": "准备季度安全演练",
        "person": "示例用户E",
        "closed": False,
        "events": [
            ("确认季度安全演练安排", "2026-01-14T10:30:00+08:00"),
            ("补充疏散路线说明", "2026-01-22T14:00:00+08:00"),
        ],
    },
    {
        "subject": "整理图书借阅登记",
        "person": "",
        "closed": False,
        "events": [
            ("更新图书借阅登记", "2026-01-16T11:20:00+08:00"),
            ("补录借阅归还记录", "2026-01-25T09:30:00+08:00"),
        ],
    },
    {
        "subject": "更新办公用品台账",
        "person": "示例用户F",
        "closed": False,
        "events": [
            ("盘点办公用品台账", "2026-01-20T08:45:00+08:00"),
            ("修正库存数量记录", "2026-01-28T13:40:00+08:00"),
        ],
    },
    {
        "subject": "核对差旅报销单据",
        "person": "示例用户G",
        "closed": True,
        "events": [
            ("提交差旅报销单据核对", "2026-01-21T09:10:00+08:00"),
            ("补齐缺少的票据说明", "2026-01-25T15:00:00+08:00"),
            ("核对完成，关闭事项", "2026-02-02T10:00:00+08:00"),
        ],
    },
    {
        "subject": "归档上季度会议纪要",
        "person": "示例用户B",
        "closed": True,
        "events": [
            ("整理上季度会议纪要", "2026-01-23T14:00:00+08:00"),
            ("补充分组讨论记录", "2026-01-29T10:30:00+08:00"),
            ("归档完成，关闭事项", "2026-02-04T16:20:00+08:00"),
        ],
    },
    {
        "subject": "清理共享盘过期目录",
        "person": "示例用户C",
        "closed": True,
        "events": [
            ("清理共享盘过期目录", "2026-01-26T09:40:00+08:00"),
            ("标记可删除的重复文件", "2026-02-01T11:15:00+08:00"),
            ("清理完成，关闭事项", "2026-02-06T09:00:00+08:00"),
        ],
    },
    {
        "subject": "确认停车位登记信息",
        "person": "",
        "closed": True,
        "events": [
            ("确认停车位登记信息", "2026-01-28T13:30:00+08:00"),
            ("信息确认无误，关闭事项", "2026-02-09T15:45:00+08:00"),
        ],
    },
]


# 避免 demo ID 里偶然出现真实数据的口径数字，方便审计时做字面扫描。
FORBIDDEN_ID_SUBSTRINGS = ("234", "204", "438")


def make_id(kind: str, seq: int, index: int = 0) -> str:
    salt = 0
    while True:
        name = f"blackboard-synthetic-demo/{kind}/{seq}/{index}"
        if salt:
            name += f"/{salt}"
        value = str(uuid.uuid5(DEMO_NAMESPACE, name))
        if not any(part in value for part in FORBIDDEN_ID_SUBSTRINGS):
            return value
        salt += 1


def build_state() -> dict:
    items = []
    for position, spec in enumerate(DEMO_ITEMS, start=1):
        events = []
        for event_index, (text, timestamp) in enumerate(spec["events"], start=1):
            events.append(
                {
                    "id": make_id("event", position, event_index),
                    "text": text,
                    "timestamp": timestamp,
                }
            )
        closed_at = events[-1]["timestamp"] if spec["closed"] else None
        items.append(
            {
                "id": make_id("item", position),
                "seq": position,
                "subject": spec["subject"],
                "person": spec["person"],
                "tags": [],
                "createdAt": events[0]["timestamp"],
                "updatedAt": events[-1]["timestamp"],
                "closedAt": closed_at,
                "events": events,
            }
        )
    return {"version": 1, "nextSeq": len(items) + 1, "items": items}


def validate(state: dict) -> None:
    assert state["version"] == 1
    items = state["items"]
    assert len(items) == 12
    assert sum(1 for item in items if item["closedAt"] is None) == 8
    assert sum(1 for item in items if item["closedAt"] is not None) == 4
    assert state["nextSeq"] > max(item["seq"] for item in items)

    seen_ids: set[str] = set()
    for item in items:
        assert uuid.UUID(item["id"])
        assert uuid.UUID(item["id"]).version == 5
        assert not any(part in item["id"] for part in FORBIDDEN_ID_SUBSTRINGS)
        assert item["id"] not in seen_ids
        seen_ids.add(item["id"])
        assert item["tags"] == []
        assert item["events"], "every demo item needs at least one event"
        assert item["createdAt"] == item["events"][0]["timestamp"]
        assert item["updatedAt"] == item["events"][-1]["timestamp"]
        for event in item["events"]:
            parsed_event_id = uuid.UUID(event["id"])
            assert parsed_event_id.version == 5
            assert not any(part in event["id"] for part in FORBIDDEN_ID_SUBSTRINGS)
            assert event["id"] not in seen_ids
            seen_ids.add(event["id"])
            datetime.fromisoformat(event["timestamp"])
        if item["closedAt"] is None:
            assert item["subject"]
        else:
            assert item["closedAt"] == item["events"][-1]["timestamp"]
            assert "关闭事项" in item["events"][-1]["text"]
            assert datetime.fromisoformat(item["closedAt"])


def main() -> None:
    state = build_state()
    validate(state)
    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    OUTPUT.write_text(
        json.dumps(state, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    print(f"wrote {OUTPUT} ({len(state['items'])} synthetic demo items)")


if __name__ == "__main__":
    main()
