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

import subprocess
import re
import dataclasses
from typing import Any, Callable, Optional
from pathlib import Path
from .env import BuildContext
from .constants import SOONG_UI_BASH
from interface.errors import ToolError
from build_error_proto import build_error_pb2

class BuildError(ToolError):
    """Custom exception for build failures."""
    def __init__(self, message: str, exit_code: int, logs: str) -> None:
        super().__init__(message)
        self.exit_code = exit_code
        self.logs = logs

@dataclasses.dataclass(frozen=True)
class BuildFailure:
    """Represents a specific failure in the build."""
    message: str
    target: Optional[str] = None
    command: Optional[str] = None
    outputs: Optional[str] = None

@dataclasses.dataclass(frozen=True)
class BuildResult:
    """Represents the outcome of a build."""
    success: bool
    exit_code: int
    failure_details: Optional[list[BuildFailure]] = None

def strip_ansi_codes(text: str) -> str:
    """Removes ANSI escape sequences from a string."""
    ansi_escape = re.compile(r'\x1B(?:[@-Z\\-_]|\[[0-?]*[ -/]*[@-~])')
    return ansi_escape.sub('', text)

def parse_build_error_proto(binary_content: bytes) -> list[BuildFailure]:
    """
    Parses the binary out/build_error protobuf file into structured BuildFailures.
    Returns a list of BuildFailure objects.
    """
    try:
        build_error = build_error_pb2.BuildError()  # type: ignore
        build_error.ParseFromString(binary_content)
    except Exception as e:
        return [BuildFailure(message=f"Failed to parse out/build_error protobuf: {e}")]

    structured_failures = []

    # 1. Parse individual action compilation failures
    for err in build_error.action_errors:
        clean_output = strip_ansi_codes(err.output.strip() if err.output else "")

        failure = BuildFailure(
            target=err.description.strip() if err.description else "",
            command=err.command.strip() if err.command else "",
            outputs=", ".join(err.artifacts) if err.artifacts else "",
            message=clean_output or (err.error.strip() if err.error else "Build action failed.")
        )
        structured_failures.append(failure)

    # 2. Parse general build error messages
    for msg in build_error.error_messages:
        structured_failures.append(BuildFailure(message=msg.strip()))

    if structured_failures:
        return structured_failures

    # Fallback if the list is empty
    return [BuildFailure(message="Build failed with no action errors or general messages in protobuf.")]

def _execute_build_command(ctx: BuildContext, targets: list[str], enforce_no_reanalysis: bool = False, progress_callback: Optional[Callable[[float, Optional[float]], None]] = None) -> int:
    """Helper to run a single Soong build command."""
    env = ctx.env
    android_build_top = env.get('ANDROID_BUILD_TOP')
    if not android_build_top:
        raise BuildError("ANDROID_BUILD_TOP not found in environment.", 1, "")

    soong_ui_path = Path(android_build_top) / SOONG_UI_BASH
    command = [str(soong_ui_path), "--make-mode"]
    if enforce_no_reanalysis:
        command.append("--enforce-no-reanalysis")
    command.extend(targets)

    process = subprocess.Popen(
        command,
        env=env,
        cwd=android_build_top,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        encoding='utf-8',
        text=True
    )

    # Progress regex: [ 10% 100/1000] ... or [ 8% 14/172 3s remaining] ...
    # Groups: 1=percent, 2=current, 3=total
    progress_re = re.compile(r"^\[\s*(\d+)%\s+(\d+)/(\d+)(?:.*)?\]")

    if process.stdout:
        for line in iter(process.stdout.readline, ''):
            if progress_callback:
                match = progress_re.match(line)
                if match:
                    current = float(match.group(2))
                    total = float(match.group(3))
                    progress_callback(current, total)

    if process.stderr:
        for line in iter(process.stderr.readline, ''):
            pass

    return process.wait()

def _create_failed_result(ctx: BuildContext, exit_code: int) -> BuildResult:
    """Helper to parse logs and create a failure result."""
    env = ctx.env
    android_build_top = env.get('ANDROID_BUILD_TOP', "")
    out_dir = env.get("OUT_DIR", "out")
    build_error_path = Path(android_build_top) / out_dir / "build_error"

    failure_details: list[BuildFailure] = [BuildFailure(message="No out/build_error protobuf found.")]

    if build_error_path.exists():
        try:
            with open(build_error_path, "rb") as f:
                failure_details = parse_build_error_proto(f.read())
        except Exception as e:
            failure_details = [BuildFailure(message=f"Failed to read out/build_error protobuf: {e}")]

    return BuildResult(success=False, exit_code=exit_code, failure_details=failure_details)

def build_targets(ctx: BuildContext, targets: list[str], clean: bool = False, enforce_no_reanalysis: bool = False, progress_callback: Optional[Callable[[float, Optional[float]], None]] = None) -> BuildResult:
    """
    Executes an Android build for the given targets.

    Use this to compile code, generate artifacts, or run phony targets like 'nothing' or 'module-info'.
    Returns a BuildResult object with success status and failure details if applicable.

    Args:
        ctx: Evaluated build configuration.
        targets: List of build targets (e.g., 'SystemUI', 'nothing'). These can be module names or Ninja targets.
        clean: If True, runs 'installclean' before building.
        enforce_no_reanalysis: If True, blocks re-running analysis and throws an error if reanalysis is required.
        progress_callback: Optional callback for progress reporting.
    """
    # Step 1: Installclean if requested
    if clean:
        exit_code = _execute_build_command(ctx, ["installclean"], enforce_no_reanalysis=False, progress_callback=None)
        if exit_code != 0:
            return _create_failed_result(ctx, exit_code)

    # Step 2: Main Build
    exit_code = _execute_build_command(ctx, targets, enforce_no_reanalysis=enforce_no_reanalysis, progress_callback=progress_callback)

    if exit_code == 0:
        return BuildResult(success=True, exit_code=0)

    return _create_failed_result(ctx, exit_code)

