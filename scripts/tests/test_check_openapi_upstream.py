import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import io
import json
import os
from pathlib import Path
import re
import ssl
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


def _build_tar_gz(
    files: dict[str, bytes],
    symlinks: dict[str, str] | None = None,
) -> bytes:
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        for path, content in files.items():
            info = tarfile.TarInfo(name=path)
            info.size = len(content)
            info.mode = 0o644
            tf.addfile(info, io.BytesIO(content))
        for path, target in (symlinks or {}).items():
            info = tarfile.TarInfo(name=path)
            info.type = tarfile.SYMTYPE
            info.linkname = target
            info.mode = 0o777
            tf.addfile(info)
    return buf.getvalue()


def build_deb(
    integration_spec: dict | None = None,
    *,
    integration_symlink_target: str | None = None,
) -> bytes:
    control = (
        "Package: unifi-native\n"
        "Version: 10.9.0-1\n"
        "Architecture: arm64\n"
        "Maintainer: Test <test@example.com>\n"
        "Description: Mock UniFi package\n"
    ).encode("utf-8")
    control_tar = _build_tar_gz({"./control": control})

    data_files: dict[str, bytes] = {}
    data_symlinks: dict[str, str] = {}
    spec_member = "./usr/lib/unifi/webapps/ROOT/api-docs/integration.json"
    if integration_symlink_target is not None:
        data_symlinks[spec_member] = integration_symlink_target
    elif integration_spec is not None:
        data_files[spec_member] = json.dumps(integration_spec).encode("utf-8")
    data_tar = _build_tar_gz(data_files, data_symlinks)

    return (
        b"!<arch>\n"
        + _ar_entry("debian-binary", b"2.0\n")
        + _ar_entry("control.tar.gz", control_tar)
        + _ar_entry("data.tar.gz", data_tar)
    )


def generate_self_signed_cert(cert_dir: Path) -> tuple[Path, Path]:
    cert_path = cert_dir / "cert.pem"
    key_path = cert_dir / "key.pem"
    subprocess.run(
        [
            "openssl",
            "req",
            "-x509",
            "-newkey",
            "rsa:2048",
            "-keyout",
            str(key_path),
            "-out",
            str(cert_path),
            "-days",
            "1",
            "-nodes",
            "-subj",
            "/CN=fw-update.ubnt.com",
            "-addext",
            "subjectAltName=DNS:fw-update.ubnt.com,DNS:dl.ui.com",
        ],
        check=True,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    return cert_path, key_path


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
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        cls.tmp_path = Path(cls.tmp.name)

        cls.cert_path, cls.key_path = generate_self_signed_cert(cls.tmp_path)

        cls.routes: dict[str, tuple[int, dict[str, str], bytes]] = {}

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                path = self.path.split("?", 1)[0]
                route = cls.routes.get(path)
                if route is None:
                    self.send_response(404)
                    self.end_headers()
                    return
                status, headers, body = route
                self.send_response(status)
                for key, value in headers.items():
                    self.send_header(key, value)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, format, *args):  # noqa: A002
                pass

        cls.https_server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        ssl_context = ssl.create_default_context(ssl.Purpose.CLIENT_AUTH)
        ssl_context.minimum_version = ssl.TLSVersion.TLSv1_2
        ssl_context.load_cert_chain(certfile=str(cls.cert_path), keyfile=str(cls.key_path))
        cls.https_server.socket = ssl_context.wrap_socket(cls.https_server.socket, server_side=True)
        cls.https_port = cls.https_server.server_address[1]
        cls.https_thread = threading.Thread(target=cls.https_server.serve_forever, daemon=True)
        cls.https_thread.start()

        cls.http_server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        cls.http_port = cls.http_server.server_address[1]
        cls.http_thread = threading.Thread(target=cls.http_server.serve_forever, daemon=True)
        cls.http_thread.start()

        cls.curl_home = cls.tmp_path / "curl-home"
        cls.curl_home.mkdir()
        (cls.curl_home / ".curlrc").write_text(
            f"cacert = {cls.cert_path}\n"
            f"resolve = fw-update.ubnt.com:{cls.https_port}:127.0.0.1\n"
            f"resolve = dl.ui.com:{cls.https_port}:127.0.0.1\n",
            encoding="utf-8",
        )

        cls.manifest_path = cls.tmp_path / "manifest.json"
        cls.manifest_path.write_text(
            json.dumps(
                {
                    "upstream": {
                        "api_version": "10.6.109",
                        "openapi_version": "3.1.0",
                        "source_package": {"version": "10.6.109-1"},
                    },
                    "snapshot": {"sha256": "0" * 64},
                }
            ),
            encoding="utf-8",
        )

    @classmethod
    def tearDownClass(cls):
        cls.https_server.shutdown()
        cls.https_server.server_close()
        cls.http_server.shutdown()
        cls.http_server.server_close()
        cls.tmp.cleanup()

    def setUp(self):
        self.routes.clear()

    def _set_firmware_index(self, package_url: str, package_sha256: str, version: str = "v10.9.0-36013-1"):
        payload = json.dumps(
            {
                "_embedded": {
                    "firmware": [
                        {
                            "platform": "uos-deb11-arm64",
                            "version": version,
                            "sha256_checksum": package_sha256,
                            "_links": {"data": {"href": package_url}},
                        }
                    ]
                }
            }
        ).encode("utf-8")
        self.routes["/api/firmware-latest"] = (200, {"Content-Type": "application/json"}, payload)

    def _run_script(
        self,
        firmware_api_url: str | None = None,
        extra_args: list[str] | None = None,
    ) -> subprocess.CompletedProcess[str]:
        url = (
            firmware_api_url
            if firmware_api_url is not None
            else f"https://fw-update.ubnt.com:{self.https_port}/api/firmware-latest"
        )
        cmd = [
            str(CHECK_SCRIPT),
            "--manifest",
            str(self.manifest_path),
            "--firmware-api-url",
            url,
        ]
        if extra_args:
            cmd.extend(extra_args)
        env = os.environ.copy()
        env["CURL_HOME"] = str(self.curl_home)
        return subprocess.run(cmd, env=env, capture_output=True, text=True, check=False)

    def _run_check(
        self,
        *,
        version: str = "v10.9.0-36013-1",
        spec_api_version: str = "10.9.0",
        spec_openapi_version: str = "3.1.0",
        package_path: str = "/packages/unifi-native.deb",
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
        self.routes[package_path] = (200, {"Content-Type": "application/octet-stream"}, deb_bytes)
        resolved_url = (
            package_url
            if package_url is not None
            else f"https://dl.ui.com:{self.https_port}{package_path}"
        )
        self._set_firmware_index(resolved_url, deb_sha256, version=version)
        return self._run_script(extra_args=extra_args)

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

    def test_accepts_debian_tilde_in_version_and_package_url(self):
        proc = self._run_check(
            version="v10.9.0~rc1-36013-1",
            spec_api_version="10.9.0~rc1",
            package_path="/packages/unifi-native_10.9.0~rc1-1.deb",
        )
        self.assertEqual(proc.returncode, 0, msg=proc.stderr)
        outputs = dict(line.split("=", 1) for line in proc.stdout.strip().splitlines())
        self.assertEqual(outputs["latest_package_version"], "10.9.0~rc1-36013-1")
        self.assertEqual(outputs["latest_api_version"], "10.9.0~rc1")

    def test_accepts_valid_https_deb_without_integration_json(self):
        deb_bytes = build_deb(None)
        deb_sha256 = hashlib.sha256(deb_bytes).hexdigest()
        self.routes["/packages/no-spec.deb"] = (200, {"Content-Type": "application/octet-stream"}, deb_bytes)
        self._set_firmware_index(f"https://dl.ui.com:{self.https_port}/packages/no-spec.deb", deb_sha256)

        proc = self._run_script()
        self.assertEqual(proc.returncode, 0, msg=proc.stderr)
        outputs = dict(line.split("=", 1) for line in proc.stdout.strip().splitlines())
        self.assertEqual(outputs["snapshot_source"], "package-version")
        self.assertEqual(outputs["update_available"], "false")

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
                (
                    "url_http_loopback",
                    {"package_url": f"http://127.0.0.1:{self.http_port}/packages/unifi-native.deb"},
                    "invalid package_url",
                ),
                ("url_file_scheme", {"package_url": "file:///etc/passwd"}, "invalid package_url"),
                ("url_userinfo", {"package_url": "https://user@dl.ui.com/unifi.deb"}, "invalid package_url"),
                ("url_cmd_sub", {"package_url": f"https://fw-download.ubnt.com/unifi-$(touch {canary}).deb"}, "invalid package_url"),
                ("url_whitespace", {"package_url": "https://fw-download.ubnt.com/unifi pkg.deb"}, "invalid package_url"),
            ]
            for label, kwargs, expected_error in cases:
                with self.subTest(case=label):
                    proc = self._run_check(**kwargs)
                    self.assertNotEqual(proc.returncode, 0)
                    self.assertIn(expected_error, proc.stderr)
                    self.assertFalse(canary.exists())

    def test_rejects_http_firmware_api_url(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            case_path = Path(tmpdir)
            canary = case_path / "canary.json"
            canary.write_text('{"openapi":"3.1.0","info":{"version":"canary-secret"}}\n', encoding="utf-8")
            deb_file = case_path / "symlink.deb"
            deb_bytes = build_deb(integration_symlink_target=str(canary))
            deb_file.write_bytes(deb_bytes)
            self._set_firmware_index(f"file://{deb_file}", hashlib.sha256(deb_bytes).hexdigest())

            saved_spec = case_path / "saved.json"
            proc = self._run_script(
                firmware_api_url=f"http://127.0.0.1:{self.http_port}/api/firmware-latest",
                extra_args=["--save-spec", str(saved_spec)],
            )
            self.assertNotEqual(proc.returncode, 0)
            self.assertFalse(saved_spec.exists())
            self.assertNotIn("canary-secret", proc.stdout)

    def test_rejects_https_to_http_redirect(self):
        deb_bytes = build_deb(None)
        deb_sha256 = hashlib.sha256(deb_bytes).hexdigest()
        self.routes["/packages/unifi-native.deb"] = (200, {"Content-Type": "application/octet-stream"}, deb_bytes)
        self.routes["/packages/redirect.deb"] = (
            302,
            {"Location": f"http://127.0.0.1:{self.http_port}/packages/unifi-native.deb"},
            b"",
        )
        self._set_firmware_index(f"https://dl.ui.com:{self.https_port}/packages/redirect.deb", deb_sha256)

        proc = self._run_script()
        self.assertNotEqual(proc.returncode, 0)

    def test_rejects_symlink_integration_json(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            case_path = Path(tmpdir)
            canary = case_path / "outside-canary.json"
            canary.write_text('{"openapi":"3.1.0","info":{"version":"canary-secret"}}\n', encoding="utf-8")
            deb_bytes = build_deb(integration_symlink_target=str(canary))
            self.routes["/packages/symlink.deb"] = (200, {"Content-Type": "application/octet-stream"}, deb_bytes)
            self._set_firmware_index(
                f"https://dl.ui.com:{self.https_port}/packages/symlink.deb",
                hashlib.sha256(deb_bytes).hexdigest(),
            )

            for use_save_spec in (False, True):
                with self.subTest(use_save_spec=use_save_spec):
                    saved_spec = case_path / "saved.json" if use_save_spec else None
                    extra_args = ["--save-spec", str(saved_spec)] if saved_spec is not None else None
                    proc = self._run_script(extra_args=extra_args)
                    self.assertNotEqual(proc.returncode, 0)
                    self.assertIn("refusing non-regular api-docs/integration.json", proc.stderr)
                    self.assertNotIn("canary-secret", proc.stdout)
                    if saved_spec is not None:
                        self.assertFalse(saved_spec.exists())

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
