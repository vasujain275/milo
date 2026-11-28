# Milo Android app

The Flutter app currently opens to a Cinematic Noir instance-entry screen at `/`. It accepts an instance address, but connection and SIMKL sign-in are not implemented yet. Android is the first planned release target. Other Flutter platform runners have not been verified for the pivot.

Android builds require Flutter 3.50.1 with Dart 3.14.0, JetBrains Runtime 25.0.4, Android Gradle Plugin 9.5.0, Kotlin Gradle Plugin 2.4.20, Gradle 9.6.0, and an installed Android SDK. From this directory, run:

```sh
flutter pub get
flutter build apk --debug
```

The debug APK is written to `build/app/outputs/flutter-apk/app-debug.apk`.

The pre-pivot app source and docs are available from archived commit [`a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113). SIMKL Android implementation is tracked in [`PIVOT_PLAN.md`](../PIVOT_PLAN.md). App setup and build commands are documented in [`docs/DEVELOPMENT.md`](../docs/DEVELOPMENT.md).
