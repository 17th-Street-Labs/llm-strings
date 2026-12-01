"""Copy the shared provider data from packages/spec into this package."""
import shutil
from pathlib import Path

root = Path(__file__).resolve().parent.parent
src = root.parent / "spec" / "data.json"
dst = root / "src" / "llm_strings" / "data.json"
shutil.copyfile(src, dst)
print("copied", src, "->", dst)
