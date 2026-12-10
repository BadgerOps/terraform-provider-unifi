import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import ssl
import subprocess
import tempfile
import threading
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
SCRIPT_PATH = REPO_ROOT / "scripts" / "check-openapi-upstream.sh"


def sha256_file(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build_deb(deb_path: Path, populate_fn) -> None:
    with tempfile.TemporaryDirectory() as staging:
        pkg_root = Path(staging) / "pkg"
        debian_dir = pkg_root / "DEBIAN"
        debian_dir.mkdir(parents=True)
        (debian_dir / "control").write_text(
            "Package: unifi-native\n"
            "Version: 10.6.110-1\n"
            "Architecture: arm64\n"
            "Maintainer: Test <test@example.com>\n"
            "Description: Test package\n",
            encoding="utf-8",
        )
        populate_fn(pkg_root)
        subprocess.run(
            ["dpkg-deb", "--build", "--root-owner-group", str(pkg_root), str(deb_path)],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.PIPE,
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


class CheckOpenAPIUpstreamTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        for tool in ("dpkg-deb", "openssl", "curl"):
            if shutil.which(tool) is None:
                raise unittest.SkipTest(f"required test tool not found: {tool}")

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

            def log_message(self, format, *args):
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

    def set_firmware_index(self, package_url: str, package_sha256: str, version: str = "v10.6.110-1"):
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

    def run_script(self, firmware_api_url: str, save_spec: Path | None = None) -> subprocess.CompletedProcess:
        cmd = [
            str(SCRIPT_PATH),
            "--manifest",
            str(self.manifest_path),
            "--firmware-api-url",
            firmware_api_url,
        ]
        if save_spec is not None:
            cmd.extend(["--save-spec", str(save_spec)])
        env = os.environ.copy()
        env["CURL_HOME"] = str(self.curl_home)
        return subprocess.run(cmd, env=env, text=True, capture_output=True)

    def test_rejects_http_firmware_api_url(self):
        with tempfile.TemporaryDirectory() as case_dir:
            case_path = Path(case_dir)
            canary = case_path / "canary.json"
            canary.write_text('{"openapi":"3.1.0","info":{"version":"canary-secret"}}\n', encoding="utf-8")
            deb_file = case_path / "symlink.deb"

            def populate(pkg_root: Path):
                api_docs = pkg_root / "usr" / "share" / "unifi" / "api-docs"
                api_docs.mkdir(parents=True)
                (api_docs / "integration.json").symlink_to(canary)

            build_deb(deb_file, populate)
            self.set_firmware_index(f"file://{deb_file}", sha256_file(deb_file))

            saved_spec = case_path / "saved.json"
            result = self.run_script(
                f"http://127.0.0.1:{self.http_port}/api/firmware-latest",
                save_spec=saved_spec,
            )
            self.assertNotEqual(result.returncode, 0)
            self.assertFalse(saved_spec.exists())
            self.assertNotIn("canary-secret", result.stdout)

    def test_rejects_file_and_unallowlisted_package_urls(self):
        with tempfile.TemporaryDirectory() as case_dir:
            case_path = Path(case_dir)
            deb_file = case_path / "valid.deb"

            def populate(pkg_root: Path):
                api_docs = pkg_root / "usr" / "share" / "unifi" / "api-docs"
                api_docs.mkdir(parents=True)
                (api_docs / "integration.json").write_text(
                    '{"openapi":"3.1.0","info":{"version":"10.6.110"}}\n',
                    encoding="utf-8",
                )

            build_deb(deb_file, populate)
            deb_sha = sha256_file(deb_file)

            rejected_urls = [
                f"file://{deb_file}",
                f"http://dl.ui.com:{self.http_port}/unifi.deb",
                "https://evil.example.com/unifi.deb",
                "https://ubnt.com.evil.com/unifi.deb",
                "https://notui.com/unifi.deb",
                "https://user@dl.ui.com/unifi.deb",
            ]
            for url in rejected_urls:
                with self.subTest(url=url):
                    self.set_firmware_index(url, deb_sha)
                    saved_spec = case_path / "saved.json"
                    result = self.run_script(
                        f"https://fw-update.ubnt.com:{self.https_port}/api/firmware-latest",
                        save_spec=saved_spec,
                    )
                    self.assertNotEqual(result.returncode, 0)
                    self.assertFalse(saved_spec.exists())
                    self.assertIn("refusing", result.stderr)

    def test_rejects_https_to_http_redirect(self):
        with tempfile.TemporaryDirectory() as case_dir:
            case_path = Path(case_dir)
            deb_file = case_path / "valid.deb"
            build_deb(deb_file, lambda _pkg_root: None)
            deb_bytes = deb_file.read_bytes()
            deb_sha = sha256_file(deb_file)

            self.routes["/unifi.deb"] = (200, {"Content-Type": "application/octet-stream"}, deb_bytes)
            self.routes["/redirect.deb"] = (
                302,
                {"Location": f"http://127.0.0.1:{self.http_port}/unifi.deb"},
                b"",
            )
            self.set_firmware_index(f"https://dl.ui.com:{self.https_port}/redirect.deb", deb_sha)

            result = self.run_script(f"https://fw-update.ubnt.com:{self.https_port}/api/firmware-latest")
            self.assertNotEqual(result.returncode, 0)

    def test_rejects_symlink_integration_json(self):
        with tempfile.TemporaryDirectory() as case_dir:
            case_path = Path(case_dir)
            canary = case_path / "outside-canary.json"
            canary.write_text('{"openapi":"3.1.0","info":{"version":"canary-secret"}}\n', encoding="utf-8")
            deb_file = case_path / "symlink.deb"

            def populate(pkg_root: Path):
                api_docs = pkg_root / "usr" / "share" / "unifi" / "api-docs"
                api_docs.mkdir(parents=True)
                (api_docs / "integration.json").symlink_to(canary)

            build_deb(deb_file, populate)
            self.routes["/symlink.deb"] = (
                200,
                {"Content-Type": "application/octet-stream"},
                deb_file.read_bytes(),
            )
            self.set_firmware_index(f"https://dl.ui.com:{self.https_port}/symlink.deb", sha256_file(deb_file))

            for use_save_spec in (False, True):
                with self.subTest(use_save_spec=use_save_spec):
                    saved_spec = case_path / "saved.json" if use_save_spec else None
                    result = self.run_script(
                        f"https://fw-update.ubnt.com:{self.https_port}/api/firmware-latest",
                        save_spec=saved_spec,
                    )
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("refusing non-regular api-docs/integration.json", result.stderr)
                    self.assertNotIn("canary-secret", result.stdout)
                    if saved_spec is not None:
                        self.assertFalse(saved_spec.exists())

    def test_accepts_valid_https_deb_with_regular_integration_json(self):
        with tempfile.TemporaryDirectory() as case_dir:
            case_path = Path(case_dir)
            spec_content = '{"openapi":"3.1.0","info":{"version":"10.6.110"}}\n'
            deb_file = case_path / "valid.deb"

            def populate(pkg_root: Path):
                api_docs = pkg_root / "usr" / "share" / "unifi" / "api-docs"
                api_docs.mkdir(parents=True)
                (api_docs / "integration.json").write_text(spec_content, encoding="utf-8")

            build_deb(deb_file, populate)
            self.routes["/valid.deb"] = (
                200,
                {"Content-Type": "application/octet-stream"},
                deb_file.read_bytes(),
            )
            self.set_firmware_index(f"https://dl.ui.com:{self.https_port}/valid.deb", sha256_file(deb_file))

            saved_spec = case_path / "saved.json"
            result = self.run_script(
                f"https://fw-update.ubnt.com:{self.https_port}/api/firmware-latest",
                save_spec=saved_spec,
            )
            self.assertEqual(result.returncode, 0, msg=result.stderr)
            values = dict(line.split("=", 1) for line in result.stdout.strip().splitlines())
            self.assertEqual(values["snapshot_source"], "packaged-api-docs")
            self.assertEqual(values["latest_api_version"], "10.6.110")
            self.assertEqual(values["latest_openapi_version"], "3.1.0")
            self.assertEqual(
                values["latest_snapshot_sha256"],
                hashlib.sha256(spec_content.encode("utf-8")).hexdigest(),
            )
            self.assertEqual(values["update_available"], "true")
            self.assertEqual(saved_spec.read_text(encoding="utf-8"), spec_content)

    def test_accepts_valid_https_deb_without_integration_json(self):
        with tempfile.TemporaryDirectory() as case_dir:
            case_path = Path(case_dir)
            deb_file = case_path / "no-spec.deb"
            build_deb(deb_file, lambda _pkg_root: None)
            self.routes["/no-spec.deb"] = (
                200,
                {"Content-Type": "application/octet-stream"},
                deb_file.read_bytes(),
            )
            self.set_firmware_index(f"https://dl.ui.com:{self.https_port}/no-spec.deb", sha256_file(deb_file))

            result = self.run_script(f"https://fw-update.ubnt.com:{self.https_port}/api/firmware-latest")
            self.assertEqual(result.returncode, 0, msg=result.stderr)
            values = dict(line.split("=", 1) for line in result.stdout.strip().splitlines())
            self.assertEqual(values["snapshot_source"], "package-version")
            self.assertEqual(values["update_available"], "false")


if __name__ == "__main__":
    unittest.main()
