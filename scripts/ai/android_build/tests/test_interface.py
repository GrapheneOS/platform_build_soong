# Copyright (C) 2026 The Android Open Source Project
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

import io
import json
import os
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

# Add the SDK root to sys.path for absolute imports
sdk_root = Path(__file__).resolve().parent.parent
if str(sdk_root) not in sys.path:
    sys.path.insert(0, str(sdk_root))


class TestInterface(unittest.TestCase):
    def test_missing_target_configuration_cli(self) -> None:
        """Verify cli.main() handles missing target configuration without UnboundLocalError on ctx."""
        from interface.cli import main
        clean_env = {k: v for k, v in os.environ.items() if k not in ("TARGET_PRODUCT", "TARGET_RELEASE", "TARGET_BUILD_VARIANT")}
        mock_stdout = io.StringIO()
        with patch.dict('os.environ', clean_env, clear=True), patch('sys.argv', ["build_sdk", "build", '{"targets": ["nothing"]}']), patch('sys.stdout', mock_stdout), self.assertRaises(SystemExit) as cm:
            main()

        self.assertEqual(cm.exception.code, 1)
        output = mock_stdout.getvalue().strip()
        response = json.loads(output)
        self.assertEqual(response.get("status"), "error")
        self.assertIn("Target configuration missing", response.get("message", ""))
        self.assertNotIn("configuration", response, "Configuration dict should not be included when ctx is None")

    def test_cli_no_args(self) -> None:
        """Verify cli.main() prints help and exits with status 1 when no subcommand is given."""
        from interface.cli import main
        with patch('sys.argv', ["build_sdk"]), self.assertRaises(SystemExit) as cm:
            main()
        self.assertEqual(cm.exception.code, 1)


if __name__ == "__main__":
    unittest.main()
