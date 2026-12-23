# rea-video (vendored, unmodified)

- Upstream: https://github.com/JuneYaooo/rea-video (Apache-2.0, see `LICENSE` and `NOTICE`)
- Pinned commit: `c11f1bd8fd3edd26a40e8f45be828be685417700`
- Source archive sha256 (codeload tar.gz of that commit): `dc31b655e74478d1d99b48f85c4faf99e90109264a11ff12cc8cfde839cd3a68`
- Kept: `rea_video/`, `pyproject.toml`, `README.md` (pyproject reads it), `LICENSE`, `NOTICE`.
- Left out: `docs/` (77 MB of sample media), `eval/`, `skills/`, `scripts/`, `i18n/`.
- No source file is edited. The media worker runs it only as a CLI subprocess
  (`rea-video decompose ... --no-stems --no-asr --no-speakers --no-whole --no-moments`),
  see `internal/media/rea_video_runner.go`. It is installed into `/opt/rea-video/venv`
  by `deploy/Dockerfile.app-source`.

To move to another commit: replace these files from that commit's archive, update the
commit and sha256 above, regenerate `constraints.txt`, and re-run the offline acceptance
run (design doc section 6, phase 5).
