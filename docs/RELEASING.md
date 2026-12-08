# Releasing & Signing `kerf`

`kerf` uses the same **`YYYY.M.N` monthly CalVer** release process as [`justintout/GIFt`](https://github.com/justintout/GIFt):

- **A tag is not the trigger — it is the result.** Do not push `v*` tags by hand.
- Trigger [`.github/workflows/release.yml`](../.github/workflows/release.yml) manually from the **Actions** tab (on `main`) or via CLI:
  ```bash
  gh workflow run release.yml
  # Or specify an exact version:
  gh workflow run release.yml -f version=2026.12.1
  ```
- The `guard` job verifies `main`, auto-computes the next `YYYY.M.N` version (counting this month's releases, e.g. `2026.12.1`, `2026.12.2`), and runs core tests.
- Linux (`amd64` Wayland+X11 & pure Wayland), macOS (Universal `arm64`+`amd64` signed & notarized `.dmg` + CLI tarball), and Windows (`amd64` + `arm64` `.zip`) build in parallel.
- Only after **every build, test, signature, and notarization passes** does `publish` create and push the `vYYYY.M.N` annotated tag, generate `checksums.txt`, attach Sigstore build provenance attestations, and publish `Kerf YYYY.M.N` with both versioned and fixed-name latest assets (`Kerf.dmg`, `kerf-linux-amd64.tar.gz`, `kerf-windows-amd64.zip`).

---

## macOS Signing & Notarization Secrets (Same Names as `GIFt`)

Configure these **5 GitHub Repository Secrets** (*Settings → Secrets and variables → Actions*):

| Secret | Description |
| :--- | :--- |
| `MACOS_CERT_P12_BASE64` | Base64-encoded `Developer ID Application` `.p12` certificate (`base64 -i cert.p12 \| pbcopy`) |
| `MACOS_CERT_PASSWORD` | Export password for the `.p12` file |
| `ASC_KEY_ID` | App Store Connect API Key ID |
| `ASC_ISSUER_ID` | App Store Connect Issuer UUID |
| `ASC_KEY_P8` | Raw contents of your `AuthKey_XXXX.p8` file |

> The workflow automatically discovers the `Developer ID Application:` identity from the imported `.p12`, installs Apple's `DeveloperIDCA` and `DeveloperIDG2CA` intermediate certificates into a throwaway keychain, notarizes via `xcrun notarytool`, staples the DMG, and deletes the keychain on exit (`if: always()`). If `MACOS_CERT_P12_BASE64` is unset, it falls back cleanly to ad-hoc signing.

---

## Windows Signing (Optional)

Windows builds ship unsigned out of the box (zero friction from CLI/Scoop/Winget). Whenever you want signed `.exe` binaries:
- **Free for OSS**: Apply at [SignPath Foundation](https://signpath.org/) (`kerf` is MIT-licensed).
- **Azure Artifact Signing**: Add `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET`, `AZURE_SIGNING_ENDPOINT`, `AZURE_SIGNING_ACCOUNT`, `AZURE_SIGNING_PROFILE` secrets and `release.yml` signs both `amd64` and `arm64` automatically.
