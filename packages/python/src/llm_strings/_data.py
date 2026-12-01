"""Loads the shared provider data (copy of packages/spec/data.json)."""
from __future__ import annotations

import json
from pathlib import Path
from typing import Any, Dict

with open(Path(__file__).with_name("data.json"), encoding="utf-8") as _f:
    DATA: Dict[str, Any] = json.load(_f)
