"""hook-stop.sh must speak the reply Claude Code hands it, not what the transcript holds."""

import json
import shutil
import subprocess
import time
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parents[2]


def spoken(tmp_path: Path, payload: dict) -> str:
    copy = tmp_path / "scripts"
    copy.mkdir()
    for name in ("hook-stop.sh", "lib.sh", "protocol.sh", "voice-defaults.json"):
        if (SCRIPTS / name).exists():
            shutil.copy(SCRIPTS / name, copy / name)
    out = tmp_path / "spoken"
    (copy / "speak.sh").write_text(
        f'#!/bin/bash\nprintf %s "$1" > "{out}.tmp" && mv "{out}.tmp" "{out}"\n'
    )
    (copy / "repo-name.sh").write_text("#!/bin/bash\n")
    for name in ("speak.sh", "repo-name.sh"):
        (copy / name).chmod(0o755)
    (copy / "voice_hooks").symlink_to(SCRIPTS / "voice_hooks")
    config = tmp_path / "config.json"
    config.write_text(json.dumps({"muted": False, "llmSummary": False, "stopMaxChars": 600}))
    env = {
        "PATH": "/usr/bin:/bin:/opt/homebrew/bin",
        "HOME": str(Path.home()),
        "VOICE_CONFIG_FILE": str(config),
    }
    subprocess.run(
        ["bash", str(copy / "hook-stop.sh")],
        input=json.dumps(payload),
        text=True,
        env=env,
        check=True,
    )
    deadline = time.monotonic() + 60
    while not out.exists() and time.monotonic() < deadline:
        time.sleep(0.05)
    return out.read_text()


def transcript(tmp_path: Path, text: str) -> str:
    path = tmp_path / "transcript.jsonl"
    path.write_text(
        json.dumps({"type": "assistant", "message": {"content": [{"type": "text", "text": text}]}})
        + "\n"
    )
    return str(path)


def test_speaks_the_reply_in_the_payload_when_the_transcript_lags(tmp_path):
    payload = {
        "transcript_path": transcript(tmp_path, "The old reply."),
        "last_assistant_message": "The new reply.",
    }
    assert spoken(tmp_path, payload) == "Claude finished: The new reply."


def test_falls_back_to_the_transcript_without_that_field(tmp_path):
    payload = {"transcript_path": transcript(tmp_path, "The old reply.")}
    assert spoken(tmp_path, payload) == "Claude finished: The old reply."
