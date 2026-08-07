// Copyright 2025 Google Inc. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package build

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"android/soong/ui/build/paths"
	"android/soong/ui/metrics"
)

const (
	cipdProxyPolicyPath = "build/soong/ui/build/cipd_proxy_policy.txtpb"
	cipdProxyUrlKey     = "CIPD_PROXY_URL"
)

type cipdProxy struct {
	cmd      *Cmd
	wg       sync.WaitGroup
	stopping atomic.Bool
	unixsock *paths.SocketAddr
}

func cipdPath(config Config) string {
	return filepath.Join("prebuilts/cipd", config.HostPrebuiltTag(), "cipd")
}

func shouldRunCIPDProxy(ctx Context, config Config) bool {
	if runtime.GOOS == "darwin" {
		// Disable CIPD proxy on Mac until we have it working, see b/425932171.
		ctx.Verbosef("Disabling CIPD proxy server on Mac for b/425932171")
		return false
	}

	cipdPath := cipdPath(config)
	_, err := os.Stat(cipdPath)
	if err != nil {
		ctx.Verbosef("cipd binary not found at %v, disabling proxy", cipdPath)
		return false
	}
	return true
}

func startCIPDProxyServer(ctx Context, config Config) *cipdProxy {
	e := ctx.BeginTrace(metrics.RunSetupTool, "cipdProxy")
	defer e.End()

	const (
		// This package is configured so that any credential (but not anonymous) can
		// read it. It contains no instance data at all
		testPkg = "android/cipd_access/general"

		// ADC=allow will prefer:
		//   * LUCI_AUTH_CREDENTIAL_HELPER, if it is in the environment.
		//   * Application Default Credentials, if available via GCE metadata service
		//     or via `gcloud auth application-default login`.
		//   * CIPD native auth (e.g. `cipd auth-login`). We don't instruct folks
		//     to log in this way in android, but it will work if someone already
		//     has this auth, e.g. from chromium development.
		authArg = "-application-default-credentials=allow"
	)

	// Prints every line in `out` prefixed with `>>`.
	printPrefixed := func(out []byte) {
		for line := range bytes.SplitSeq(bytes.TrimSuffix(out, []byte("\n")), []byte("\n")) {
			ctx.Printf(">> %s", bytes.TrimSpace(line))
		}
	}

	cipdExe := cipdPath(config)
	switch config.cipdAuthConfig {
	case CIPD_AUTH_CHECK, CIPD_AUTH_REQUIRE:
		// anonymous function call so we can scope the trace.
		func() {
			e := ctx.BeginTrace(metrics.RunSetupTool, "cipdAuthCheck")
			defer e.End()

			ctx.Status.Status("Checking CIPD Access...")
			aclCheckCmd := Command(ctx, config, nil, "cipd acl-check", cipdExe,
				"acl-check", "-reader", authArg, testPkg)

			if out, err := aclCheckCmd.CombinedOutput(); err != nil {
				ctx.Printf("$ %s acl-check -reader %s %s", cipdExe, authArg, testPkg)
				printPrefixed(out)

				if aclCheckCmd.Cmd.ProcessState != nil && aclCheckCmd.Cmd.ProcessState.ExitCode() == 2 {
					// Pass; the output already shows the account does not have access.
				} else {
					ctx.Printf("Unknown error: %s", err)
				}

				ctx.Println()
				ctx.Printf("$ %s auth-info", cipdExe)
				out, _ = Command(ctx, config, nil, "cipd auth-info", cipdExe, "auth-info", authArg).CombinedOutput()
				printPrefixed(out)

				ctx.Println()
				ctx.Printf("For Googlers see go/android-cipd-auth.")
				ctx.Println()
				ctx.Printf("Otherwise, if you are using `gcloud` for auth, run:")
				ctx.Printf("   gcloud auth application-default login --disable-quota-project")
				ctx.Println()
				ctx.Printf("And try again.")
				ctx.Println()

				if config.cipdAuthConfig == CIPD_AUTH_REQUIRE {
					ctx.Printf("To make this check non-blocking, set $%s=%s",
						CipdAuthConfigEnvVar, CIPD_AUTH_CHECK)
					ctx.Println()
					ctx.Fatalf("CIPD auth check was required.\n")
				} else {
					ctx.Printf("To skip this check entirely, set $%s=%s",
						CipdAuthConfigEnvVar, CIPD_AUTH_SKIP)
				}
			}
		}()
	case CIPD_AUTH_SKIP, CIPD_AUTH_DISABLE:
		// Nothing to do here.

	default:
		ctx.Fatalf("Unknown cipdAuthConfig: %s", config.cipdAuthConfig)
	}

	ctx.Status.Status("Starting CIPD proxy server...")

	socketPath := absPath(ctx, filepath.Join(config.SoongOutDir(), "cipd_proxy.sock"))
	if _, err := os.Stat(socketPath); err == nil {
		ctx.Verbosef("%s was not cleaned up from the last build, deleting it.", socketPath)
		if err := os.Remove(socketPath); err != nil {
			ctx.Fatal(err)
		}
	}

	unixsock, err := paths.SocketAddrFactory(socketPath, paths.UsedInNsjail)
	if err != nil {
		ctx.Fatal(err)
	}

	cipdArgs := []string{
		"proxy", "-proxy-policy", cipdProxyPolicyPath,
		"-log-level", "warning",
		"-unix-socket", unixsock.Name,
	}
	if config.cipdAuthConfig != CIPD_AUTH_DISABLE {
		cipdArgs = append(cipdArgs, authArg)
	}

	cipdCmd := fmt.Sprintf("cipd %s", strings.Join(cipdArgs, " "))
	ctx.Verbosef("Starting CIPD proxy server with: %s", cipdCmd)

	cmd := Command(ctx, config, nil, "cipd proxy", cipdExe, cipdArgs...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		ctx.Fatal(err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		ctx.Fatal(err)
	}

	if err := cmd.Start(); err != nil {
		ctx.Fatal(err)
	}
	cp := &cipdProxy{cmd: cmd, unixsock: unixsock}
	cp.wg.Go(func() {
		// Log any error output from cipd until it exits.

		bufReader := bufio.NewReader(stderr)
		for {
			l, err := bufReader.ReadString('\n')
			if err != nil {
				if errors.Is(err, io.EOF) {
					if !cp.stopping.Load() {
						err := cmd.Wait()
						ctx.Printf("cipd: unexpected EOF, process exited with %v", err)
					}
					break
				}
				ctx.Printf("cipd: stderr read error: %v %v", l, err)
				break
			}
			ctx.Printf("cipd: %v", l)
		}
	})

	bufReader := bufio.NewReader(stdout)
	for {
		l, err := bufReader.ReadString('\n')
		if errors.Is(err, io.EOF) {
			ctx.Printf("cipd: unexpected EOF: %v\n", l)
			// The stderr goroutine will handle the EOF
			cp.wg.Wait()
		}

		if err != nil {
			cp.Stop(ctx)
			ctx.Fatalf("Got %v reading from cipd process", err)
		}
		if strings.HasPrefix(l, cipdProxyUrlKey) {
			proxyUrl := strings.TrimSpace(l[len(cipdProxyUrlKey)+1:])
			if proxyUrl != "unix://"+unixsock.Name {
				cp.Stop(ctx)
				ctx.Fatalf("unexpected unix socket returned by cipd proxy: %s, expected unix://%s", proxyUrl, unixsock.Name)
			}
			config.environ.Set(cipdProxyUrlKey, proxyUrl)
			config.environ.Set("SOONG_USE_CIPD_PROXY", "true")
			ctx.Verbosef("Started CIPD proxy listening on %s", proxyUrl)
			break
		}
	}
	return cp
}

func (c *cipdProxy) Stop(ctx Context) {
	c.stopping.Store(true)
	c.cmd.Process.Kill()
	c.wg.Wait()
	if err := os.Remove(c.unixsock.OriginalName); err != nil && !os.IsNotExist(err) {
		ctx.Printf("failed to clean up cipd proxy socket %s: %v.\n", c.unixsock.OriginalName, err)
	}
	c.unixsock.Cleanup()
}
