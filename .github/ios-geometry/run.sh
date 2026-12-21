#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Copyright (c) 2026 Daniel Delgado Ramos
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
# The whole probe ends by itself inside this many seconds, well before the step's
# and the job's own timeouts: a job that GitHub cancels at its timeout keeps no log.
geometry_deadline=$(( $(date +%s) + ${TASK_GEOMETRY_BUDGET:-2100} ))
# Seconds the UI test bundle may take to build, and each device's UI tests to run.
# A healthy runner builds in about a minute and tests a device in a few; past these
# the step is stuck, not slow.
geometry_build_timeout=${TASK_GEOMETRY_BUILD_TIMEOUT:-900}
geometry_test_timeout=${TASK_GEOMETRY_TEST_TIMEOUT:-1200}
# watchdog SECONDS COMMAND...: runs COMMAND for at most SECONDS, or what is left of
# the budget if that is sooner. perl's alarm survives the exec and ends the command
# with SIGALRM (status 142), so whatever stops making progress fails here, and says why.
watchdog() {
  local limit=$1 left
  shift
  left=$(( geometry_deadline - $(date +%s) ))
  [ "$left" -ge "$limit" ] || limit=$left
  [ "$limit" -ge 1 ] || limit=1
  perl -e 'alarm shift @ARGV; exec @ARGV or die "exec: $!"' "$limit" "$@"
}
phase() {
  printf '%s FYNE_UIKIT_DEVICE %s\n' "$(date -u +%FT%TZ)" "$*"
}
# Load, swap and the busiest processes by CPU and by memory: a booted simulator, and
# the app under test, compete with the build and the test runner for the runner's
# few cores and little memory.
runner_load() {
  printf '%s FYNE_UIKIT_LOAD %s load=%s swap=%s\n' "$(date -u +%FT%TZ)" "$1" \
    "$(sysctl -n vm.loadavg 2>/dev/null)" "$(sysctl -n vm.swapusage 2>/dev/null)"
  { ps -Ao pid=,pcpu=,rss=,comm= -r 2>/dev/null | head -n 4
    ps -Ao pid=,pcpu=,rss=,comm= -m 2>/dev/null | head -n 4; } | sed 's/^/  /' || true
}
sampler=
# Every three minutes while a long command runs, so a stall says what the runner did.
start_sampler() {
  (while sleep 180; do runner_load "$1"; done) 2>/dev/null &
  sampler=$!
}
stop_sampler() {
  if [ -n "$sampler" ]; then
    pkill -P "$sampler" >/dev/null 2>&1 || true
    kill "$sampler" >/dev/null 2>&1 || true
    wait "$sampler" 2>/dev/null || true
    sampler=
  fi
}
started=()
cleanup() {
  stop_sampler
  geometry_deadline=$(( $(date +%s) + 300 ))
  for simulator in ${started[@]+"${started[@]}"}; do
    watchdog 120 xcrun simctl shutdown "$simulator" >/dev/null 2>&1 || true
  done
  # A watchdog ends xcodebuild, not the test runner and the app it drives in the
  # simulator: whatever a shutdown could not stop would hold the runner after this step.
  if pgrep -x launchd_sim >/dev/null 2>&1; then
    echo 'A simulator outlived its shutdown; stopping it' >&2
    pkill -9 -x launchd_sim >/dev/null 2>&1 || true
  fi
  runner_load "phase=end"
}
trap cleanup EXIT
# What the probe said, what the simulator logged about it and any crash report.
diagnose() {
  local simulator=$1 kind=$2 since=$3 report
  echo "::group::Geometry probe output ($kind)"
  cat "$RUNNER_TEMP/geometry-$kind.stdout" "$RUNNER_TEMP/geometry-$kind.stderr" 2>/dev/null || true
  echo "::endgroup::"
  echo "::group::Simulator log of the probe ($kind)"
  # Bounded: on a struggling simulator log show itself can run until the step times out.
  geometry_deadline=$(( geometry_deadline + 180 ))
  watchdog 180 xcrun simctl spawn "$simulator" log show --style compact --start "$since" \
    --predicate 'process == "Geometry" OR eventMessage CONTAINS "io.fyne.geometry"' 2>&1 | tail -n 300 || true
  echo "::endgroup::"
  for report in $(ls -t "$HOME"/Library/Logs/DiagnosticReports/Geometry* 2>/dev/null | head -n 2 || true); do
    echo "::group::Crash report $report"
    head -c 20000 "$report" || true
    echo
    echo "::endgroup::"
  done
}
printf 'Runner: %s cores, %s bytes of memory\n' "$(sysctl -n hw.ncpu 2>/dev/null)" "$(sysctl -n hw.memsize 2>/dev/null)"
runner_load "phase=start"
probe_app="$RUNNER_TEMP/Geometry.app"
mkdir -p "$probe_app"
cp "$TASK_GEOMETRY_BINARY" "$probe_app/Geometry"
cp "$root/.github/ios-geometry/Info.plist" "$probe_app/Info.plist"
codesign --force --sign - "$probe_app"
watchdog 300 xcrun simctl list devices available --json > "$RUNNER_TEMP/geometry-devices.json"
task_simulator_sdk=$(xcrun --sdk iphonesimulator --show-sdk-version)
python3 - "$RUNNER_TEMP/geometry-devices.json" "$task_simulator_sdk" > "$RUNNER_TEMP/geometry-devices.txt" <<'PY'
import json,sys
devices=json.load(open(sys.argv[1]))['devices']
# Use the selected stable Xcode SDK, never an installed beta simulator runtime.
runtimes=['com.apple.CoreSimulator.SimRuntime.iOS-'+sys.argv[2].replace('.','-')]
for kind in ('iPhone','iPad'):
    found=next(((runtime,d) for runtime in runtimes for d in devices.get(runtime,[])
                if d.get('isAvailable') and d['name'].startswith(kind)),None)
    if found is None:
        raise SystemExit('Required UIKit simulator unavailable: '+kind)
    runtime,device=found
    print(kind,device['udid'],device['state'])
    print('UIKit probe: '+runtime+' / '+device['name'],file=sys.stderr)
PY
# The UI test bundle is built once, for the runner's own architecture, before any
# simulator boots: built per device and for both simulator architectures, next to a
# booted simulator, it took the whole of a device's time on a busy runner and the
# tests never started.
case "$(uname -m)" in
  arm64) geometry_arch=arm64 ;;
  x86_64) geometry_arch=x86_64 ;;
  *) echo 'Unsupported Apple simulator architecture' >&2; exit 1 ;;
esac
phase "phase=build"
start_sampler "phase=building"
if ! watchdog "$geometry_build_timeout" xcodebuild build-for-testing \
  -project "$root/.github/ios-geometry/UIKitGeometry.xcodeproj" -scheme GeometryUITests \
  -destination 'generic/platform=iOS Simulator' -derivedDataPath "$RUNNER_TEMP/geometry-ui" \
  ARCHS="$geometry_arch" ONLY_ACTIVE_ARCH=NO CODE_SIGNING_ALLOWED=NO; then
  stop_sampler
  phase "phase=build-failed"
  runner_load "phase=build-failed"
  exit 1
fi
stop_sampler
geometry_xctestrun=$(ls "$RUNNER_TEMP"/geometry-ui/Build/Products/*.xctestrun | head -n 1)
phase "phase=built"
runner_load "phase=built"
while read -r kind simulator state; do
  phase "kind=$kind simulator=$simulator phase=boot"
  if [ "$state" != Booted ]; then
    watchdog 300 xcrun simctl boot "$simulator"
  fi
  started+=("$simulator")
  watchdog 600 xcrun simctl bootstatus "$simulator" -b
  phase "kind=$kind simulator=$simulator phase=install"
  runner_load "kind=$kind phase=install"
  watchdog 600 xcrun simctl install "$simulator" "$probe_app"
  # Launched once on its own first: XCTest says only that the label never appeared,
  # and an app that exits at launch (a Go panic leaves no crash report) or traps in
  # UIKit must say why.
  phase "kind=$kind simulator=$simulator phase=launch"
  runner_load "kind=$kind phase=launch"
  since=$(date '+%Y-%m-%d %H:%M:%S')
  watchdog 300 xcrun simctl launch --terminate-running-process \
    --stdout="$RUNNER_TEMP/geometry-$kind.stdout" --stderr="$RUNNER_TEMP/geometry-$kind.stderr" \
    "$simulator" io.fyne.geometry
  sleep 10
  runner_load "kind=$kind phase=launched"
  if ! watchdog 120 xcrun simctl terminate "$simulator" io.fyne.geometry; then
    echo "The geometry probe exited within 10 s of its launch, or the simulator stopped answering" >&2
    diagnose "$simulator" "$kind" "$since"
    exit 1
  fi
  phase "kind=$kind simulator=$simulator phase=test"
  runner_load "kind=$kind phase=test"
  since=$(date '+%Y-%m-%d %H:%M:%S')
  start_sampler "kind=$kind phase=testing"
  if ! watchdog "$geometry_test_timeout" xcodebuild test-without-building \
    -xctestrun "$geometry_xctestrun" -destination "id=$simulator" -parallel-testing-enabled NO \
    -resultBundlePath "$RUNNER_TEMP/geometry-ui-$kind.xcresult"; then
    stop_sampler
    phase "kind=$kind simulator=$simulator phase=failed"
    runner_load "kind=$kind phase=failed"
    diagnose "$simulator" "$kind" "$since"
    exit 1
  fi
  stop_sampler
  phase "kind=$kind simulator=$simulator phase=passed"
  watchdog 120 xcrun simctl shutdown "$simulator"
done < "$RUNNER_TEMP/geometry-devices.txt"
