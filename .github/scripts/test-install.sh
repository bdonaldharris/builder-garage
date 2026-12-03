#!/bin/sh
# test-install.sh: exercise install.sh from this checkout.
#
#   .github/scripts/test-install.sh
#
# Every install goes into a temporary directory, which is removed afterwards.
# It needs Go (the version go.mod declares), git, and make, and runs on macOS
# and Linux. CI runs it on both. .github/scripts/test-version.sh covers how the
# version is derived.

set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
installer=$root/install.sh

work=$(mktemp -d "${TMPDIR:-/tmp}/garage-install-test.XXXXXX")
trap 'rm -rf -- "$work"' EXIT

# Keep Go's caches where they already are, even when a test changes HOME.
GOCACHE=$(go env GOCACHE)
GOMODCACHE=$(go env GOMODCACHE)
export GOCACHE GOMODCACHE

failures=0
pass() { printf 'ok   %s\n' "$1"; }
fail() {
	printf 'FAIL %s\n' "$1"
	failures=$((failures + 1))
}
check() { # check NAME COMMAND...
	name=$1
	shift
	if "$@"; then pass "$name"; else fail "$name"; fi
}
contains() { grep -F -- "$2" "$1" >/dev/null; }

# Build a clean base PATH: strip any directory that already has a 'garage'
# binary, so tests that set up controlled PATH environments are not affected
# by an existing garage installation on the developer's or CI machine.
# When 'go' lives in the same directory as an existing 'garage' (e.g.
# /opt/homebrew/bin), that directory gets stripped. Restore 'go' by symlinking
# it into a wrapper directory that contains only 'go'.
clean_path=
old_IFS=$IFS
IFS=:
for _cdir in $PATH; do
	IFS=$old_IFS
	[ -z "$_cdir" ] && _cdir=.
	if [ ! -x "$_cdir/garage" ]; then
		clean_path="${clean_path:+$clean_path:}$_cdir"
	fi
done
IFS=$old_IFS
unset old_IFS _cdir
go_wrapper=$work/go-wrapper
mkdir -p "$go_wrapper"
ln -s "$(command -v go)" "$go_wrapper/go"
clean_path="$go_wrapper:$clean_path"

status_before=$(git -C "$root" status --porcelain)

# 1. Install into a new directory that is not on PATH.
dir="$work/new dir/bin"
out=$work/first.out
if sh "$installer" --install-dir "$dir" >"$out" 2>&1; then pass "installs into --install-dir"; else
	cat "$out"
	fail "installs into --install-dir"
fi
check "creates the install directory" test -d "$dir"
check "installed garage runs garage version" "$dir/garage" version
# The version is derived from the checkout, exactly as "make build" derives it.
# In CI's shallow clone, without tags, that is the abbreviated commit.
derived=$(make -s -C "$root" version)
check "reports the derived version" contains "$out" "garage version $derived"
check "the derived version is not empty" test -n "$derived"
check "explains the PATH change" contains "$out" "is not on your PATH"
check "says skills are installed separately" contains "$out" "Skills are installed separately, per project."
check "leaves only garage in the install directory" test "$(ls -A "$dir")" = garage

# 2. Run again: the binary is upgraded in place.
out=$work/second.out
if VERSION=9.9.9 sh "$installer" --install-dir="$dir/" >"$out" 2>&1; then pass "runs again"; else
	cat "$out"
	fail "runs again"
fi
check "reports the replacement" contains "$out" "Replaced the existing $dir/garage"
check "upgrades in place" sh -c '"$1" version | grep -F 9.9.9 >/dev/null' sh "$dir/garage"
check "leaves no staged file behind" test "$(ls -A "$dir")" = garage

# 3. Default directory, already on PATH: no PATH hint.
home=$work/home
mkdir -p "$home/.local/bin"
out=$work/default.out
if HOME=$home PATH="$home/.local/bin:$clean_path" sh "$installer" >"$out" 2>&1; then pass "installs into ~/.local/bin by default"; else
	cat "$out"
	fail "installs into ~/.local/bin by default"
fi
check "default install runs" "$home/.local/bin/garage" version
check "no PATH hint when on PATH" sh -c '! grep -F "is not on your PATH" "$1" >/dev/null' sh "$out"

# 4. No go command on PATH: fail clearly, install nothing.
tools=$work/tools
mkdir -p "$tools"
for t in sh sed head dirname mktemp cp mv chmod mkdir rm cat; do
	ln -s "$(command -v "$t")" "$tools/$t"
done
dir=$work/nogo/bin
out=$work/nogo.out
if PATH=$tools sh "$installer" --install-dir "$dir" >"$out" 2>&1; then fail "fails without go"; else pass "fails without go"; fi
check "explains the missing go" contains "$out" "no go command is on PATH"
check "installs nothing without go" test ! -e "$work/nogo"

# 5. An older go: fail clearly, install nothing, never ask Go for a toolchain.
stub=$work/oldgo
mkdir -p "$stub"
cat >"$stub/go" <<'EOF'
#!/bin/sh
if [ "${GOTOOLCHAIN:-}" != local ]; then
	echo "stub go: GOTOOLCHAIN is not local" >&2
	exit 98
fi
if [ "$1 $2" = "env GOVERSION" ]; then
	echo go1.20.1
	exit 0
fi
echo "stub go: unexpected call: $*" >&2
exit 99
EOF
chmod 755 "$stub/go"
dir=$work/oldgo-install/bin
out=$work/oldgo.out
if PATH="$stub:$PATH" sh "$installer" --install-dir "$dir" >"$out" 2>&1; then fail "fails with an older go"; else pass "fails with an older go"; fi
check "explains the older go" contains "$out" "the go command on PATH is Go 1.20.1"
check "installs nothing with an older go" test ! -e "$work/oldgo-install"

# 6. An install directory that is a file: fail, change nothing.
file=$work/not-a-dir
echo keep >"$file"
if sh "$installer" --install-dir "$file" >"$work/file.out" 2>&1; then fail "rejects a file as the install directory"; else pass "rejects a file as the install directory"; fi
check "leaves that file unchanged" test "$(cat "$file")" = keep

# 7. Unknown arguments are rejected.
if sh "$installer" --bogus >/dev/null 2>&1; then fail "rejects unknown arguments"; else pass "rejects unknown arguments"; fi

# 8. The checkout is unchanged.
check "leaves the checkout unchanged" test "$(git -C "$root" status --porcelain)" = "$status_before"

# A. Direction 2 baseline: install into PATH-preceding dir, no competing binary.
# install_dir is on PATH first; nothing else has a garage => no block.
home_a=$work/home-a
mkdir -p "$home_a/.local/bin"
local_bin_a=$home_a/.local/bin
out=$work/a.out
if HOME=$home_a PATH="$local_bin_a:$clean_path" sh "$installer" >"$out" 2>&1; then
	pass "A: new install, no competing binary, not blocked"
else
	cat "$out"
	fail "A: new install, no competing binary, not blocked"
fi
check "A: garage installed" test -x "$local_bin_a/garage"

# B. Direction 2: new install into PATH-preceding dir, competing binary later in PATH.
# install_dir is on PATH first; competing_dir has an existing garage => block.
home_b=$work/home-b
competing_b=$work/competing-b/bin
mkdir -p "$home_b/.local/bin" "$competing_b"
local_bin_b=$home_b/.local/bin
printf '#!/bin/sh\nprintf "garage version v0.6.0\n"\n' >"$competing_b/garage"
chmod 755 "$competing_b/garage"
out=$work/b.out
if HOME=$home_b PATH="$local_bin_b:$competing_b:$clean_path" sh "$installer" >"$out" 2>&1; then
	fail "B: new install with competing binary should be blocked"
else
	pass "B: new install with competing binary is blocked"
fi
check "B: conflict notice in output" contains "$out" "source build would shadow an existing garage installation"
check "B: install dir is empty (nothing installed)" test ! -e "$local_bin_b/garage"

# C. Direction 2 override: same as B, but with --allow-shadow => installs, warning printed.
home_c=$work/home-c
competing_c=$work/competing-c/bin
mkdir -p "$home_c/.local/bin" "$competing_c"
local_bin_c=$home_c/.local/bin
printf '#!/bin/sh\nprintf "garage version v0.6.0\n"\n' >"$competing_c/garage"
chmod 755 "$competing_c/garage"
out=$work/c.out
if HOME=$home_c PATH="$local_bin_c:$competing_c:$clean_path" sh "$installer" --allow-shadow >"$out" 2>&1; then
	pass "C: --allow-shadow installs despite competing binary"
else
	cat "$out"
	fail "C: --allow-shadow installs despite competing binary"
fi
check "C: warning still printed" contains "$out" "Warning: source build will shadow"
check "C: garage installed" test -x "$local_bin_c/garage"

# D. Reinstall, no competing binary: not blocked.
home_d=$work/home-d
mkdir -p "$home_d/.local/bin"
local_bin_d=$home_d/.local/bin
# First install to put a binary at the target.
HOME=$home_d PATH="$local_bin_d:$clean_path" sh "$installer" >/dev/null 2>&1 || true
out=$work/d.out
if HOME=$home_d PATH="$local_bin_d:$clean_path" sh "$installer" >"$out" 2>&1; then
	pass "D: reinstall with no competing binary not blocked"
else
	cat "$out"
	fail "D: reinstall with no competing binary not blocked"
fi
check "D: garage still installed" test -x "$local_bin_d/garage"

# E. Reinstall preserving existing conflict: not blocked, diagnostic note printed.
home_e=$work/home-e
competing_e=$work/competing-e/bin
mkdir -p "$home_e/.local/bin" "$competing_e"
local_bin_e=$home_e/.local/bin
printf '#!/bin/sh\nprintf "garage version v0.6.0\n"\n' >"$competing_e/garage"
chmod 755 "$competing_e/garage"
# First install to put a binary at the target (simulating a prior install into install_dir).
HOME=$home_e PATH="$local_bin_e:$competing_e:$clean_path" sh "$installer" --allow-shadow >/dev/null 2>&1 || true
out=$work/e.out
if HOME=$home_e PATH="$local_bin_e:$competing_e:$clean_path" sh "$installer" >"$out" 2>&1; then
	pass "E: reinstall preserving existing conflict not blocked"
else
	cat "$out"
	fail "E: reinstall preserving existing conflict not blocked"
fi
check "E: diagnostic note printed" contains "$out" "also has"
check "E: garage still installed" test -x "$local_bin_e/garage"

# F. Direction 1: install to dir that follows a competing binary on PATH.
# competing_f precedes install_dir_f on PATH; post-install note fires with conflicting version.
home_f=$work/home-f
install_dir_f=$work/install-f/bin
competing_f=$work/competing-f/bin
mkdir -p "$home_f" "$competing_f"
printf '#!/bin/sh\nprintf "garage version v0.6.0\n"\n' >"$competing_f/garage"
chmod 755 "$competing_f/garage"
out=$work/f.out
if HOME=$home_f PATH="$competing_f:$install_dir_f:$clean_path" sh "$installer" --install-dir "$install_dir_f" >"$out" 2>&1; then
	pass "F: Direction 1 install not blocked"
else
	cat "$out"
	fail "F: Direction 1 install not blocked"
fi
check "F: installed garage" test -x "$install_dir_f/garage"
check "F: post-install note names conflicting binary" contains "$out" "which comes before"
check "F: post-install note includes conflicting version" contains "$out" "v0.6.0"

# G. Duplicate PATH entries, new install: no false positive from Direction 2.
# PATH has install_dir listed twice; no competing garage anywhere => installs normally.
home_g=$work/home-g
mkdir -p "$home_g/.local/bin"
local_bin_g=$home_g/.local/bin
out=$work/g.out
if HOME=$home_g PATH="$local_bin_g:$local_bin_g:$clean_path" sh "$installer" >"$out" 2>&1; then
	pass "G: duplicate PATH entries cause no false positive"
else
	cat "$out"
	fail "G: duplicate PATH entries cause no false positive"
fi
check "G: garage installed" test -x "$local_bin_g/garage"

# H. Duplicate PATH entries, reinstall: no spurious self-conflict diagnostic.
# PATH has install_dir listed twice; a binary already exists at install_dir (reinstall).
# install_dir appears twice, so after find_install_dir is set, the scan sees install_dir
# again; the correction ensures it is skipped, producing no conflict output.
home_h=$work/home-h
mkdir -p "$home_h/.local/bin"
local_bin_h=$home_h/.local/bin
# First install to put a binary at the target.
HOME=$home_h PATH="$local_bin_h:$clean_path" sh "$installer" >/dev/null 2>&1 || true
out=$work/h.out
if HOME=$home_h PATH="$local_bin_h:$local_bin_h:$clean_path" sh "$installer" >"$out" 2>&1; then
	pass "H: reinstall with duplicate PATH entries not blocked"
else
	cat "$out"
	fail "H: reinstall with duplicate PATH entries not blocked"
fi
check "H: no conflict note printed" sh -c '! grep -F "also has" "$1" >/dev/null' sh "$out"
check "H: garage still installed" test -x "$local_bin_h/garage"

if [ "$failures" -ne 0 ]; then
	printf '\n%d check(s) failed\n' "$failures"
	exit 1
fi
printf '\nall install.sh checks passed\n'
