#!/bin/sh
# Signs build/bin/SEOAIO Desktop.app with a Developer ID and the hardened runtime, has Apple notarize it and
# staples the ticket, so macOS opens the downloaded app without "Apple could not verify". release.sh runs it
# when SEOAIO_SIGN_IDENTITY is set; without it the app keeps the ad-hoc signature that Wails gives it.
#   SEOAIO_SIGN_IDENTITY   "Developer ID Application: <name> (<team>)", or "-" to sign ad hoc with the hardened
#                          runtime and try the app under it
#   SEOAIO_SIGN_KEYCHAIN   optional: the keychain that holds the identity, unlocked
#   SEOAIO_NOTARY_KEY      optional: an App Store Connect API key (.p8 file) for notarytool, with
#   SEOAIO_NOTARY_KEY_ID   its key ID and
#   SEOAIO_NOTARY_ISSUER   its issuer ID. Without them the app is signed but not notarized.
set -eu
cd "$(dirname "$0")/.."
app="build/bin/SEOAIO Desktop.app"
identity=${SEOAIO_SIGN_IDENTITY:?set SEOAIO_SIGN_IDENTITY}
[ -d "$app" ] || { echo "no $app: build it first" >&2; exit 1; }

# The app is one universal program with no frameworks inside, so it is signed without --deep. It needs no
# entitlements: WebKit runs in processes of the system, and Go does not write code at run time.
set -- --force --options runtime --sign "$identity"
[ "$identity" = - ] || set -- "$@" --timestamp
[ -z "${SEOAIO_SIGN_KEYCHAIN:-}" ] || set -- "$@" --keychain "$SEOAIO_SIGN_KEYCHAIN"
codesign "$@" "$app"
codesign --verify --strict --verbose=2 "$app"

if [ -z "${SEOAIO_NOTARY_KEY:-}" ]; then
	echo "signed but not notarized: set SEOAIO_NOTARY_KEY, SEOAIO_NOTARY_KEY_ID and SEOAIO_NOTARY_ISSUER" >&2
	exit 0
fi
[ "$identity" != - ] || { echo "Apple notarizes only an app signed with a Developer ID" >&2; exit 1; }
work=$(mktemp -d "${TMPDIR:-/tmp}/seoaio-notary.XXXXXX")
trap 'rm -rf "$work"' EXIT
ditto -c -k --norsrc --noextattr --noacl --keepParent "$app" "$work/app.zip"
echo "notarizing (Apple takes a few minutes)"
xcrun notarytool submit "$work/app.zip" --wait --output-format json \
	--key "$SEOAIO_NOTARY_KEY" --key-id "${SEOAIO_NOTARY_KEY_ID:?}" --issuer "${SEOAIO_NOTARY_ISSUER:?}" >"$work/result.json"
status=$(plutil -extract status raw -o - "$work/result.json")
if [ "$status" != Accepted ]; then
	id=$(plutil -extract id raw -o - "$work/result.json")
	echo "Apple did not notarize the app: $status" >&2
	xcrun notarytool log "$id" --key "$SEOAIO_NOTARY_KEY" --key-id "$SEOAIO_NOTARY_KEY_ID" --issuer "$SEOAIO_NOTARY_ISSUER" >&2
	exit 1
fi
# The ticket goes into the app, so it opens without asking Apple, even offline.
xcrun stapler staple "$app"
spctl --assess --type execute --verbose=2 "$app"
