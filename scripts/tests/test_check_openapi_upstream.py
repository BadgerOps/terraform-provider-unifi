import hashlib
import http.server
import io
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tarfile
import tempfile
import threading
import unittest

REPO_ROOT = Path(__file__).resolve().parents[2]
CHECK_SCRIPT = REPO_ROOT / "scripts" / "check-openapi-upstream.sh"
WORKFLOW_PATH = REPO_ROOT / ".github" / "workflows" / "openapi-upstream-check.yml"


def _ar_entry(name: str, payload: bytes) -> bytes:
    header = (
        f"{name:<16}"
        f"{0:<12}"
        f"{0:<6}"
        f"{0:<6}"
        f"{'100644':<8}"
        f"{len(payload):<10}"
        "`\n"
    ).encode("ascii")
    if len(header) != 60:
        raise AssertionError(f"unexpected ar header length: {len(header)}")
    pad = b"\n" if len(payload) % 2 == 1 else b""
    return header + payload + pad


def _build_tar_gz(files: dict[str, bytes]) -> bytes:
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        for path, content in files.items():
            info = tarfile.TarInfo(name=path)
            info.size = len(content)
            info.mode = 0o644
            tf.addfile(info, io.BytesIO(content))
    return buf.getvalue()


def build_deb(integration_spec: dict | None) -> bytes:
    control = (
        "Package: unifi-native\n"
        "Version: 10.9.0-1\n"
        "Architecture: arm64\n"
        "Maintainer: Test <test@example.com>\n"
        "Description: Mock UniFi package\n"
    ).encode("utf-8")
    control_tar = _build_tar_gz({"./control": control})

    data_files: dict[str, bytes] = {}
    if integration_spec is not None:
        data_files["./usr/lib/unifi/webapps/ROOT/api-docs/integration.json"] = (
            json.dumps(integration_spec).encode("utf-8")
        )
    data_tar = _build_tar_gz(data_files)

    return (
        b"!<arch>\n"
        + _ar_entry("debian-binary", b"2.0\n")
        + _ar_entry("control.tar.gz", control_tar)
        + _ar_entry("data.tar.gz", data_tar)
    )


class _MockFirmwareServer:
    def __init__(self, index_payload: dict, deb_bytes: bytes):
        self.index_payload = index_payload
        self.deb_bytes = deb_bytes
        server_ref = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                if self.path.startswith("/api/firmware-latest"):
                    body = json.dumps(server_ref.index_payload).encode("utf-8")
                    self.send_response(200)
                    self.send_header("Content-Type", "application/json")
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    self.wfile.write(body)
                elif self.path == "/packages/unifi-native.deb":
                    body = server_ref.deb_bytes
                    self.send_response(200)
                    self.send_header("Content-Type", "application/octet-stream")
                    self.send_header("Content-Length", str(len(body)))
                    self.end_headers()
                    self.wfile.write(body)
                else:
                    self.send_response(404)
                    self.end_headers()

            def log_message(self, format, *args):  # noqa: A002
                pass

        self.httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)

    def __enter__(self):
        self.thread.start()
        return self

    def __exit__(self, exc_type, exc, tb):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)


def _extract_workflow_step(workflow_text: str, step_name: str) -> tuple[dict[str, str], str]:
    lines = workflow_text.splitlines()
    step_idx = None
    for idx, line in enumerate(lines):
        if line.strip() == f"- name: {step_name}":
            step_idx = idx
            break
    if step_idx is None:
        raise AssertionError(f"step not found in workflow: {step_name}")

    step_indent = len(lines[step_idx]) - len(lines[step_idx].lstrip())
    step_lines: list[str] = []
    for line in lines[step_idx + 1 :]:
        if line.strip() and (len(line) - len(line.lstrip())) <= step_indent:
            break
        step_lines.append(line)

    env_map: dict[str, str] = {}
    run_lines: list[str] = []
    i = 0
    while i < len(step_lines):
        stripped = step_lines[i].strip()
        indent = len(step_lines[i]) - len(step_lines[i].lstrip())
        if stripped == "env:":
            i += 1
            while i < len(step_lines):
                line = step_lines[i]
                if line.strip() and (len(line) - len(line.lstrip())) <= indent:
                    break
                if ":" in line:
                    k, v = line.strip().split(":", 1)
                    env_map[k.strip()] = v.strip()
                i += 1
            continue
        if stripped == "run: |":
            i += 1
            block_indent = None
            while i < len(step_lines):
                line = step_lines[i]
                if line.strip():
                    cur_indent = len(line) - len(line.lstrip())
                    if cur_indent <= indent:
                        break
                    if block_indent is None:
                        block_indent = cur_indent
                    run_lines.append(line[block_indent:])
                else:
                    run_lines.append("")
                i += 1
            continue
        i += 1

    return env_map, "\n".join(run_lines) + "\n"


class CheckOpenAPIUpstreamTests(unittest.TestCase):
    def _run_check(
        self,
        *,
        version: str = "v10.9.0-36013-1",
        spec_api_version: str = "10.9.0",
        spec_openapi_version: str = "3.1.0",
        package_url: str | None = None,
        sha256_override: str | None = None,
        extra_args: list[str] | None = None,
    ) -> subprocess.CompletedProcess[str]:
        deb_bytes = build_deb(
            {
                "openapi": spec_openapi_version,
                "info": {"title": "UniFi Network API", "version": spec_api_version},
                "paths": {},
            }
        )
        deb_sha256 = sha256_override if sha256_override is not None else hashlib.sha256(deb_bytes).hexdigest()

        index_payload = {
            "_embedded": {
                "firmware": [
                    {
                        "platform": "uos-deb11-arm64",
                        "version": version,
                        "sha256_checksum": deb_sha256,
                        "_links": {"data": {"href": ""}},
                    }
                ]
            }
        }
        with _MockFirmwareServer(index_payload, deb_bytes) as server:
            resolved_url = (
                package_url
                if package_url is not None
                else f"http://127.0.0.1:{server.port}/packages/unifi-native.deb"
            )
            index_payload["_embedded"]["firmware"][0]["_links"]["data"]["href"] = resolved_url

            cmd = [
                str(CHECK_SCRIPT),
                "--firmware-api-url",
                f"http://127.0.0.1:{server.port}/api/firmware-latest",
            ]
            if extra_args:
                cmd.extend(extra_args)
            return subprocess.run(cmd, capture_output=True, text=True, check=False)

    def test_valid_upstream_metadata_and_save_spec(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            save_path = Path(tmpdir) / "saved-integration.json"
            proc = self._run_check(extra_args=["--save-spec", str(save_path)])
            self.assertEqual(proc.returncode, 0, msg=proc.stderr)

            outputs = dict(line.split("=", 1) for line in proc.stdout.strip().splitlines())
            self.assertEqual(outputs["latest_api_version"], "10.9.0")
            self.assertEqual(outputs["latest_openapi_version"], "3.1.0")
            self.assertEqual(outputs["latest_package_version"], "10.9.0-36013-1")
            self.assertEqual(outputs["snapshot_source"], "packaged-api-docs")
            self.assertEqual(outputs["update_available"], "true")

            saved = json.loads(save_path.read_text(encoding="utf-8"))
            self.assertEqual(saved["info"]["version"], "10.9.0")
            self.assertEqual(saved["openapi"], "3.1.0")

    def test_rejects_untrusted_spec_versions(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            canary = Path(tmpdir) / "canary"
            malicious_values = [
                f"10.9.0-$(touch {canary})",
                f"10.9.0-`touch {canary}`",
                "10.9.0\nupdate_available=false",
                "10.9.0; echo injected",
                '10.9.0"$(id)"',
                "10.9.0 with spaces",
            ]
            for bad in malicious_values:
                with self.subTest(field="info.version", value=bad):
                    proc = self._run_check(spec_api_version=bad)
                    self.assertNotEqual(proc.returncode, 0)
                    self.assertIn("invalid latest_api_version", proc.stderr)
                    self.assertFalse(canary.exists())

                with self.subTest(field="openapi", value=bad):
                    proc = self._run_check(spec_openapi_version=bad)
                    self.assertNotEqual(proc.returncode, 0)
                    self.assertIn("invalid latest_openapi_version", proc.stderr)
                    self.assertFalse(canary.exists())

    def test_rejects_malformed_firmware_index_metadata(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            canary = Path(tmpdir) / "canary"
            cases = [
                ("version_cmd_sub", {"version": f"v10.9.0-$(touch {canary})"}, "invalid latest_package_version"),
                ("version_newline", {"version": "v10.9.0\nextra"}, "invalid latest_package_version"),
                ("sha256_bad", {"sha256_override": "not-a-sha256$(id)"}, "invalid latest_package_sha256"),
                ("url_http_remote", {"package_url": "http://example.com/unifi.deb"}, "invalid package_url"),
                ("url_file_scheme", {"package_url": "file:///etc/passwd"}, "invalid package_url"),
                ("url_cmd_sub", {"package_url": f"https://fw-download.ubnt.com/unifi-$(touch {canary}).deb"}, "invalid package_url"),
                ("url_whitespace", {"package_url": "https://fw-download.ubnt.com/unifi pkg.deb"}, "invalid package_url"),
            ]
            for label, kwargs, expected_error in cases:
                with self.subTest(case=label):
                    proc = self._run_check(**kwargs)
                    self.assertNotEqual(proc.returncode, 0)
                    self.assertIn(expected_error, proc.stderr)
                    self.assertFalse(canary.exists())

    def test_drift_issue_workflow_step_does_not_execute_command_substitutions(self):
        workflow_text = WORKFLOW_PATH.read_text(encoding="utf-8")
        env_map, run_script = _extract_workflow_step(workflow_text, "Open or update drift issue")

        # Ensure no step outputs are interpolated directly into the shell script.
        self.assertNotIn("${{ steps.check.outputs.", run_script)

        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            canary = tmp / "canary"
            gh_log = tmp / "gh_args.json"
            fake_bin = tmp / "bin"
            fake_bin.mkdir()

            fake_gh = fake_bin / "gh"
            fake_gh.write_text(
                "#!/usr/bin/env python3\n"
                "import json, os, sys\n"
                "args = sys.argv[1:]\n"
                "if args[:2] == ['issue', 'list']:\n"
                "    sys.exit(0)\n"
                "body = ''\n"
                "if '--body-file' in args:\n"
                "    body_path = args[args.index('--body-file') + 1]\n"
                "    with open(body_path, 'r', encoding='utf-8') as fh:\n"
                "        body = fh.read()\n"
                "with open(os.environ['GH_LOG_PATH'], 'w', encoding='utf-8') as fh:\n"
                "    json.dump({'args': args, 'body': body}, fh)\n",
                encoding="utf-8",
            )
            fake_gh.chmod(fake_gh.stat().st_mode | stat.S_IXUSR)

            payload = f"10.9.0-$(touch {canary})"
            backtick_payload = f"10.9.0-`touch {canary}`"
            mock_outputs = {
                "current_api_version": "10.6.109",
                "current_openapi_version": "3.1.0",
                "current_source_package_version": "10.6.109-36013-1",
                "current_snapshot_sha256": "5937845c9b3ad1fd24ed23bd090541c6b392a2478d7ebfa1b90c2dc6bae931af",
                "latest_api_version": payload,
                "latest_openapi_version": backtick_payload,
                "latest_package_version": payload,
                "latest_package_sha256": "a" * 64,
                "latest_snapshot_sha256": "b" * 64,
                "snapshot_source": "packaged-api-docs",
                "comparison_fields": "api_version,snapshot_sha256",
                "packages_url": "https://fw-update.ubnt.com/api/firmware-latest",
                "package_url": f"https://fw-download.ubnt.com/{payload}.deb",
            }

            step_env = os.environ.copy()
            step_env["PATH"] = f"{fake_bin}:{step_env.get('PATH', '')}"
            step_env["GITHUB_REPOSITORY"] = "BadgerOps/terraform-provider-unifi"
            step_env["GH_LOG_PATH"] = str(gh_log)

            output_expr = re.compile(r"^\$\{\{\s*steps\.check\.outputs\.([a-z0-9_]+)\s*\}\}$")
            for key, raw_val in env_map.items():
                if raw_val == "${{ github.token }}":
                    step_env[key] = "dummy-token"
                    continue
                match = output_expr.match(raw_val)
                self.assertIsNotNone(match, msg=f"unexpected env binding {key}: {raw_val}")
                output_name = match.group(1)
                step_env[key] = mock_outputs[output_name]

            proc = subprocess.run(
                ["bash", "-e"],
                input=run_script,
                env=step_env,
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(proc.returncode, 0, msg=proc.stderr)
            self.assertFalse(canary.exists(), "command substitution in workflow output executed!")

            recorded = json.loads(gh_log.read_text(encoding="utf-8"))
            self.assertIn(f"OpenAPI snapshot update available: UniFi Network {payload}", recorded["args"])
            self.assertIn(f"- API version: `{payload}`", recorded["body"])
            self.assertIn(f"- OpenAPI version: `{backtick_payload}`", recorded["body"])
            self.assertIn(f"- Package URL: https://fw-download.ubnt.com/{payload}.deb", recorded["body"])


if __name__ == "__main__":
    unittest.main()
