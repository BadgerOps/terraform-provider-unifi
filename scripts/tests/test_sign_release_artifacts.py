import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile
import unittest


REPO_ROOT = Path(__file__).resolve().parents[2]
SIGN_SCRIPT = REPO_ROOT / "scripts" / "sign-release-artifacts.sh"
RELEASE_WORKFLOW = REPO_ROOT / ".github" / "workflows" / "release.yml"


FAKE_GPG = """#!/usr/bin/env bash
set -euo pipefail

printf '%s\\n' "$*" >> "${FAKE_GPG_ARGV_LOG}"
if [[ -r "/proc/$$/cmdline" ]]; then
  tr '\\0' ' ' < "/proc/$$/cmdline" >> "${FAKE_GPG_CMDLINE_LOG}"
  printf '\\n' >> "${FAKE_GPG_CMDLINE_LOG}"
fi

mode=""
output=""
args=("$@")
for ((i = 0; i < ${#args[@]}; i++)); do
  case "${args[$i]}" in
    --import) mode="import" ;;
    --list-secret-keys) mode="list" ;;
    --detach-sign) mode="sign" ;;
    --output)
      i=$((i + 1))
      output="${args[$i]}"
      ;;
  esac
done

case "${mode}" in
  import)
    cat > /dev/null
    ;;
  list)
    printf 'fpr:::::::::0123456789ABCDEF0123456789ABCDEF01234567:\\n'
    ;;
  sign)
    cat > "${FAKE_GPG_STDIN_LOG}"
    printf 'FAKE-DETACHED-SIGNATURE\\n' > "${output}"
    ;;
  *)
    echo "unexpected gpg invocation: $*" >&2
    exit 1
    ;;
esac
"""


class SignReleaseArtifactsTests(unittest.TestCase):
    def _run_sign_script(self, passphrase: str) -> tuple[Path, str, str, str]:
        with tempfile.TemporaryDirectory() as tmpdir:
            root = Path(tmpdir)
            bin_dir = root / "bin"
            dist_dir = root / "dist"
            bin_dir.mkdir()
            dist_dir.mkdir()

            fake_gpg = bin_dir / "gpg"
            fake_gpg.write_text(FAKE_GPG, encoding="utf-8")
            fake_gpg.chmod(fake_gpg.stat().st_mode | stat.S_IXUSR)

            version = "0.7.2"
            checksum_file = dist_dir / f"terraform-provider-unifi_{version}_SHA256SUMS"
            checksum_file.write_text("deadbeef  terraform-provider-unifi_0.7.2_linux_amd64.zip\n", encoding="utf-8")
            sig_file = dist_dir / f"terraform-provider-unifi_{version}_SHA256SUMS.sig"

            argv_log = root / "argv.log"
            cmdline_log = root / "cmdline.log"
            stdin_log = root / "stdin.log"

            env = os.environ.copy()
            env.update({
                "PATH": f"{bin_dir}:{env.get('PATH', '')}",
                "GPG_PRIVATE_KEY": "-----BEGIN PGP PRIVATE KEY BLOCK-----\nfake\n-----END PGP PRIVATE KEY BLOCK-----",
                "PASSPHRASE": passphrase,
                "FAKE_GPG_ARGV_LOG": str(argv_log),
                "FAKE_GPG_CMDLINE_LOG": str(cmdline_log),
                "FAKE_GPG_STDIN_LOG": str(stdin_log),
            })

            result = subprocess.run(
                ["bash", str(SIGN_SCRIPT), version, str(dist_dir)],
                env=env,
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(result.returncode, 0, msg=f"stderr: {result.stderr}\nstdout: {result.stdout}")
            self.assertTrue(sig_file.is_file() and sig_file.stat().st_size > 0)

            argv_text = argv_log.read_text(encoding="utf-8")
            cmdline_text = cmdline_log.read_text(encoding="utf-8") if cmdline_log.exists() else ""
            stdin_text = stdin_log.read_text(encoding="utf-8")
            return sig_file, argv_text, cmdline_text, stdin_text

    def test_passphrase_passed_on_stdin_not_cmdline(self):
        for passphrase in [
            "canary-passphrase-12345",
            r"-n\leading-dash\and\backslashes",
            "-e --passphrase-like-secret",
        ]:
            with self.subTest(passphrase=passphrase):
                _, argv_text, cmdline_text, stdin_text = self._run_sign_script(passphrase)
                self.assertIn("--pinentry-mode loopback", argv_text)
                self.assertIn("--passphrase-fd 0", argv_text)
                self.assertNotRegex(argv_text, r"--passphrase(?:\s|=)")
                self.assertNotIn(passphrase, argv_text)
                self.assertNotIn(passphrase, cmdline_text)
                self.assertEqual(stdin_text, f"{passphrase}\n")

    def test_release_workflow_uses_passphrase_fd_0(self):
        content = RELEASE_WORKFLOW.read_text(encoding="utf-8")
        self.assertIn("--passphrase-fd 0", content)
        self.assertIn("--pinentry-mode loopback", content)
        self.assertIn("printf '%s\\n' \"${PASSPHRASE}\" | gpg", content)
        self.assertIsNone(re.search(r"--passphrase(?:\s|=)", content))


if __name__ == "__main__":
    unittest.main()
