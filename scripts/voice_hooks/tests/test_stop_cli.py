import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import stop  # noqa: E402

STOP_PY = Path(__file__).resolve().parent.parent / "stop.py"


def _args(**overrides):
    ns = stop.build_parser().parse_args(
        ["--max-chars", str(overrides.pop("max_chars", 600))]
        + [f"--{k.replace('_', '-')}={v}" for k, v in overrides.items()]
    )
    return ns


def test_resolve_snippet_verbatim_under_cap():
    args = _args(max_chars=600)
    assert stop.resolve_snippet("A short reply.", args) == "A short reply."


def test_resolve_snippet_empty_input():
    args = _args(max_chars=600)
    assert stop.resolve_snippet("   ", args) == ""


def test_resolve_snippet_truncates_over_cap_without_llm_summary():
    long_text = "First sentence goes here with plenty of words to pad it out. " * 10
    long_text += "This is the true final sentence."
    args = _args(max_chars=100, llm_summary="false")
    result = stop.resolve_snippet(long_text, args)
    assert result.endswith("This is the true final sentence.")
    assert result != long_text.strip()


def test_resolve_snippet_unlimited_returns_full_text():
    long_text = "Word " * 300 + "Final sentence."
    args = _args(max_chars=0)
    result = stop.resolve_snippet(long_text, args)
    assert result.strip() == " ".join(long_text.split())


def test_cli_smoke_via_subprocess():
    result = subprocess.run(
        [sys.executable, str(STOP_PY), "--max-chars", "600", "--llm-summary", "false"],
        input="Hello from a test.",
        capture_output=True,
        text=True,
        check=True,
    )
    assert result.stdout.strip() == "Hello from a test."


def _summarized(monkeypatch, text, summary):
    monkeypatch.setattr(stop, "ollama_summarize", lambda *a, **k: summary)
    return stop.resolve_snippet(text, _args(max_chars=100, llm_summary="true"))


def test_summary_is_followed_by_the_closing_question(monkeypatch):
    text = "The files are split and the tests pass. " * 5 + "Do you want me to commit them?"
    assert (
        _summarized(monkeypatch, text, "Files are split.")
        == "Files are split. Do you want me to commit them?"
    )


def test_summary_stands_alone_without_a_closing_question(monkeypatch):
    text = "Is it done? " + "The tests pass. " * 10
    assert _summarized(monkeypatch, text, "Tests pass.") == "Tests pass."


def test_the_model_is_not_asked_to_summarize_the_closing_question(monkeypatch):
    seen = []
    monkeypatch.setattr(
        stop, "ollama_summarize", lambda text, *a, **k: seen.append(text) or "Done."
    )
    stop.resolve_snippet(
        "The tests pass. " * 10 + "Commit them?", _args(max_chars=100, llm_summary="true")
    )
    assert "Commit them?" not in seen[0]
