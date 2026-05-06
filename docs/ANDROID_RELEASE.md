# Android release APK

GitHub Actions builds the Android APK when `VERSION` changes on `main`.

The release workflow:

1. builds and pushes the API image to GHCR
2. builds a signed Android release APK
3. creates or updates the GitHub Release
4. attaches the APK as `milo-android-<VERSION>.apk`

## GitHub repo secrets

Add these secrets in GitHub:

`Settings -> Secrets and variables -> Actions -> Repository secrets`

| Secret | Value |
|---|---|
| `GOOGLE_WEB_CLIENT_ID` | Google OAuth **Web application** client ID used by backend token verification |
| `API_BASE_URL` | `https://milo-api.vasujain.me` |
| `ANDROID_KEYSTORE_BASE64` | base64 of the release keystore file |
| `ANDROID_KEYSTORE_PASSWORD` | release keystore password |
| `ANDROID_KEY_ALIAS` | release key alias |
| `ANDROID_KEY_PASSWORD` | release key password |

## Generate release keystore

Run once on your machine and keep the keystore private:

```bash
keytool -genkeypair \
  -v \
  -storetype PKCS12 \
  -keystore milo-release.keystore \
  -alias milo-release \
  -keyalg RSA \
  -keysize 2048 \
  -validity 10000
```

Base64 encode it for GitHub Actions:

```bash
base64 -w 0 milo-release.keystore > milo-release.keystore.base64
```

Use file contents as `ANDROID_KEYSTORE_BASE64`.

macOS alternative:

```bash
base64 -i milo-release.keystore | tr -d '\n' > milo-release.keystore.base64
```

## Get release SHA fingerprints

Google Sign-In on Android needs an Android OAuth client for the signing certificate.

```bash
keytool -list -v \
  -keystore milo-release.keystore \
  -alias milo-release
```

Copy the `SHA1` fingerprint. Also keep `SHA256` handy.

## Google Cloud Console setup

Go to:

`Google Cloud Console -> APIs & Services -> Credentials`

Keep the existing **Web application** OAuth client. Its client ID goes into:

- GitHub secret `GOOGLE_WEB_CLIENT_ID`
- API env `GOOGLE_CLIENT_ID`

Add a new OAuth client:

- Application type: `Android`
- Name: `Milo Android Release`
- Package name: `me.vasujain.milo`
- SHA-1 certificate fingerprint: release keystore SHA1

If Google asks for SHA-256 in other setup screens, use the release keystore SHA256.

## Local signed build test

```bash
export ANDROID_KEYSTORE_PATH=/absolute/path/to/milo-release.keystore
export ANDROID_KEYSTORE_PASSWORD='<password>'
export ANDROID_KEY_ALIAS='milo-release'
export ANDROID_KEY_PASSWORD='<password>'

cd app
flutter build apk --release \
  --build-name=0.1.0 \
  --build-number=1 \
  --dart-define=GOOGLE_WEB_CLIENT_ID='717003345779-4d51f0vomgjigmmo0rsk0o26spvhmvm5.apps.googleusercontent.com' \
  --dart-define=API_BASE_URL='https://milo-api.vasujain.me'
```

Output:

```text
app/build/app/outputs/flutter-apk/app-release.apk
```

## Notes

- Do not commit the keystore.
- Do not commit keystore passwords.
- Do not rotate the release keystore unless you are ready to publish a new Android OAuth client fingerprint and handle app upgrade/signing implications.
