# Sourced by script/test, script/server, script/dev, script/reports,
# script/sniff and script/cost.
#
# Their tools (go, elm, node) come from docket's flake dev shell, which sets
# FLAKE_DEV_SHELL=docket; DOCKET_DEV_SHELL_ENTERED marks that nix develop has
# already been tried once, so a flake that fails to set it cannot loop.

# enter_dev_shell NAME ROOT [ARGS...] returns 0 when already in docket's dev
# shell, re-runs ROOT/script/NAME with ARGS inside it otherwise (and does not
# return), and returns 1 with a message on stderr when it cannot.
enter_dev_shell() {
	name=$1
	root=$2
	shift 2
	if [ "${FLAKE_DEV_SHELL:-}" = docket ]; then
		return 0
	fi
	case $root in
	*[?#]*)
		echo "script/$name: refusing to enter the dev shell: the path $root contains ? or #" >&2
		return 1
		;;
	esac
	if [ -n "${DOCKET_DEV_SHELL_ENTERED:-}" ]; then
		echo "script/$name: nix develop did not enter docket's dev shell (FLAKE_DEV_SHELL is not docket); check flake.nix" >&2
		return 1
	fi
	if ! command -v nix >/dev/null 2>&1; then
		echo "script/$name: nix not found; install it from https://nixos.org/download and enable flakes" >&2
		return 1
	fi
	DOCKET_DEV_SHELL_ENTERED=1
	export DOCKET_DEV_SHELL_ENTERED
	exec nix develop "$root" -c "$root/script/$name" "$@"
}
