#!/bin/sh
# Installs MiSalaTV on Linux, from its own apt or dnf repository:
#
#	curl -fsSL https://ali3nated0.github.io/misalatv/install.sh | sudo sh
#
# It adds the repository and its key, and installs the misalatv package. New
# versions then come with the system's updates.
set -eu

site=https://ali3nated0.github.io/misalatv

say() { echo "misala.tv: $*" >&2; }

get() { # get <file on the site> <where to>
	mkdir -p "$(dirname "$2")"
	if command -v curl >/dev/null 2>&1; then curl -fsSL "$site/$1" -o "$2.new"; else wget -qO "$2.new" "$site/$1"; fi
	chmod 644 "$2.new"
	mv "$2.new" "$2"
}

# All in a function, so a download cut in the middle runs nothing.
main() {
	if command -v pacman >/dev/null 2>&1; then
		say "on Arch it comes from the AUR, without sudo: yay -S misalatv-bin (or paru)"
		exit 1
	fi
	if [ "$(id -u)" != 0 ]; then
		say "run it with sudo: curl -fsSL $site/install.sh | sudo sh"
		exit 1
	fi
	case "$(uname -m)" in
	x86_64 | aarch64) ;;
	*) say "there is no package for $(uname -m), only x86-64 and 64-bit ARM"; exit 1 ;;
	esac
	if command -v apt-get >/dev/null 2>&1; then
		get misalatv.asc /etc/apt/keyrings/misalatv.asc
		get misalatv.sources /etc/apt/sources.list.d/misalatv.sources
		apt-get update -q
		DEBIAN_FRONTEND=noninteractive apt-get install -y -o Dpkg::Options::=--force-confold misalatv
	elif command -v dnf >/dev/null 2>&1; then
		get misalatv.asc /etc/pki/rpm-gpg/RPM-GPG-KEY-misalatv
		get misalatv.repo /etc/yum.repos.d/misalatv.repo
		dnf install -y misalatv
	else
		say "this system has neither apt nor dnf: see https://github.com/ALi3naTEd0/misalatv#install"
		exit 1
	fi
}

main </dev/null
