# OAuth WebView Implementation

**Component:** `OAuthWebView`  
**Location:** `lib/features/providers/presentation/oauth_webview.dart`

---

## Design Specification Reference

See [SCREENS.md Section 10.2: Provider OAuth WebView](../../SCREENS.md#102-provider-oauth-webview)

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│                      ← Safe Area →                          │
├─────────────────────────────────────────────────────────────┤
│  ✕                 Connect Trakt                            │  AppBar (56px)
│                                                             │
├─────────────────────────────────────────────────────────────┤
│ ▓▓▓▓▓▓▓▓▓▓▓▓▓▓░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░  │  Progress (4px)
├─────────────────────────────────────────────────────────────┤
│                                                             │
│                                                             │
│                    WebView Content                          │
│                 (Provider Auth Page)                        │
│                                                             │
│                                                             │
│                                                             │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

---

## Component Structure

```
OAuthWebView (StatefulWidget)
└── Scaffold
    ├── AppBar
    │   ├── leading: CloseButton (X icon)
    │   └── title: Text ("Connect [Provider]")
    ├── body: Column
    │   ├── LinearProgressIndicator (conditional, loading state)
    │   └── Expanded
    │       └── WebViewWidget
    │           ├── controller: WebViewController
    │           └── navigationDelegate: _handleNavigation
    └── backgroundColor: MiloColors.surface
```

---

## Overview

### Purpose

The OAuth WebView provides an in-app browser for third-party provider authentication flows (AniList and Trakt). It handles the complete OAuth authorization code flow:

1. User initiates connection from Settings
2. WebView opens with provider's authorization URL
3. User logs in and authorizes Milo
4. Provider redirects with authorization code
5. App intercepts redirect, closes WebView
6. Returns result to caller for token exchange

### Key Features

| Feature | Description |
|---------|-------------|
| Full-screen modal | Presented as a full-screen dialog over Settings |
| Progress indication | Linear progress bar shows page load state |
| Redirect interception | Captures OAuth callback URLs before navigation |
| Error handling | Graceful handling of network errors and auth failures |
| Result callback | Returns success/error/cancelled to caller |

### Design Philosophy

From [DESIGN.md](../../../DESIGN.md):

- **Surface background** (`#0E0E0E`) for the modal
- **Minimal chrome** to keep focus on provider auth page
- **Electric blue accents** (`#84ADFF`) for progress indicator
- **Clean dismissal** with standard X close button

---

## Props/Parameters

### OAuthWebView Widget

```dart
/// Full-screen WebView for OAuth provider authentication.
/// 
/// Presents the provider's authorization page and captures the redirect
/// callback to complete the OAuth flow.
class OAuthWebView extends StatefulWidget {
  const OAuthWebView({
    super.key,
    required this.providerName,
    required this.authUrl,
    required this.redirectUri,
    required this.onComplete,
  });

  /// Display name of the provider ("Trakt" or "AniList")
  final String providerName;

  /// Full authorization URL from backend
  /// Example: https://trakt.tv/oauth/authorize?client_id=...
  final String authUrl;

  /// Redirect URI to intercept
  /// Example: milo://oauth/trakt
  final String redirectUri;

  /// Callback invoked when OAuth flow completes (success/error/cancel)
  final void Function(OAuthResult) onComplete;

  @override
  State<OAuthWebView> createState() => _OAuthWebViewState();
}
```

### OAuthResult Model

```dart
/// Result of OAuth WebView flow.
@freezed
class OAuthResult with _$OAuthResult {
  /// Authorization successful, code captured from redirect
  const factory OAuthResult.success({
    required String code,
    String? state,
  }) = OAuthSuccess;

  /// User cancelled the flow (closed WebView before completion)
  const factory OAuthResult.cancelled() = OAuthCancelled;

  /// Error occurred during authentication
  const factory OAuthResult.error({
    required String message,
    Object? error,
  }) = OAuthError;
}
```

---

## Complete Flutter Implementation

### Main Widget

```dart
import 'package:flutter/material.dart';
import 'package:freezed_annotation/freezed_annotation.dart';
import 'package:webview_flutter/webview_flutter.dart';

part 'oauth_webview.freezed.dart';

/// Full-screen WebView for OAuth provider authentication.
class OAuthWebView extends StatefulWidget {
  const OAuthWebView({
    super.key,
    required this.providerName,
    required this.authUrl,
    required this.redirectUri,
    required this.onComplete,
  });

  final String providerName;
  final String authUrl;
  final String redirectUri;
  final void Function(OAuthResult) onComplete;

  @override
  State<OAuthWebView> createState() => _OAuthWebViewState();
}

class _OAuthWebViewState extends State<OAuthWebView> {
  late final WebViewController _controller;
  bool _isLoading = true;
  bool _hasCompleted = false;

  @override
  void initState() {
    super.initState();
    _initializeController();
  }

  void _initializeController() {
    _controller = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..setBackgroundColor(const Color(0xFF0E0E0E))
      ..setNavigationDelegate(
        NavigationDelegate(
          onNavigationRequest: _handleNavigationRequest,
          onPageStarted: (_) => _setLoading(true),
          onPageFinished: (_) => _setLoading(false),
          onWebResourceError: _handleWebResourceError,
        ),
      )
      ..loadRequest(Uri.parse(widget.authUrl));
  }

  void _setLoading(bool loading) {
    if (mounted) {
      setState(() => _isLoading = loading);
    }
  }

  /// Intercept navigation to detect OAuth redirect callback
  NavigationDecision _handleNavigationRequest(NavigationRequest request) {
    final url = request.url;

    // Check if this is our redirect URI
    if (url.startsWith(widget.redirectUri)) {
      _handleRedirect(url);
      return NavigationDecision.prevent;
    }

    return NavigationDecision.navigate;
  }

  /// Parse OAuth callback URL and complete the flow
  void _handleRedirect(String url) {
    if (_hasCompleted) return;
    _hasCompleted = true;

    try {
      final uri = Uri.parse(url);
      
      // Check for authorization code
      final code = uri.queryParameters['code'];
      final state = uri.queryParameters['state'];
      final error = uri.queryParameters['error'];
      final errorDescription = uri.queryParameters['error_description'];

      if (error != null) {
        // Provider returned an error
        _completeWithError(
          errorDescription ?? 'Authorization failed: $error',
        );
      } else if (code != null) {
        // Success - we have the authorization code
        _completeWithSuccess(code, state);
      } else {
        // Unexpected callback format
        _completeWithError('Invalid callback URL: missing code parameter');
      }
    } catch (e) {
      _completeWithError('Failed to parse callback URL: $e');
    }
  }

  void _completeWithSuccess(String code, String? state) {
    widget.onComplete(OAuthResult.success(code: code, state: state));
    _closeWebView();
  }

  void _completeWithError(String message) {
    widget.onComplete(OAuthResult.error(message: message));
    _closeWebView();
  }

  void _handleWebResourceError(WebResourceError error) {
    debugPrint('WebView error: ${error.description}');
    
    // Only show error if it's a critical navigation failure
    if (error.errorType == WebResourceErrorType.hostLookup ||
        error.errorType == WebResourceErrorType.timeout ||
        error.errorType == WebResourceErrorType.connect) {
      _completeWithError('Network error: ${error.description}');
    }
  }

  void _handleClose() {
    if (_hasCompleted) return;
    _hasCompleted = true;

    widget.onComplete(const OAuthResult.cancelled());
    _closeWebView();
  }

  void _closeWebView() {
    if (mounted) {
      Navigator.of(context).pop();
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      appBar: AppBar(
        backgroundColor: MiloColors.surface,
        elevation: 0,
        leading: IconButton(
          icon: const Icon(Icons.close, color: MiloColors.onSurface),
          onPressed: _handleClose,
          tooltip: 'Close',
        ),
        title: Text(
          'Connect ${widget.providerName}',
          style: GoogleFonts.manrope(
            fontSize: 18,
            fontWeight: FontWeight.w600,
            color: MiloColors.onSurface,
          ),
        ),
        centerTitle: true,
      ),
      body: Column(
        children: [
          // Loading progress indicator
          if (_isLoading)
            LinearProgressIndicator(
              backgroundColor: MiloColors.surfaceContainerLow,
              valueColor: AlwaysStoppedAnimation<Color>(
                MiloColors.primary,
              ),
              minHeight: 4,
            )
          else
            const SizedBox(height: 4),

          // WebView content
          Expanded(
            child: WebViewWidget(controller: _controller),
          ),
        ],
      ),
    );
  }
}
```

---

## State Management

### Controller Lifecycle

```dart
class _OAuthWebViewState extends State<OAuthWebView> {
  late final WebViewController _controller;
  bool _isLoading = true;
  bool _hasCompleted = false;

  @override
  void initState() {
    super.initState();
    _initializeController();
  }

  void _initializeController() {
    _controller = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..setBackgroundColor(const Color(0xFF0E0E0E))
      ..setNavigationDelegate(NavigationDelegate(
        onNavigationRequest: _handleNavigationRequest,
        onPageStarted: (_) => setState(() => _isLoading = true),
        onPageFinished: (_) => setState(() => _isLoading = false),
        onWebResourceError: _handleWebResourceError,
      ))
      ..loadRequest(Uri.parse(widget.authUrl));
  }
}
```

**Key Points:**

| State Variable | Purpose |
|----------------|---------|
| `_controller` | WebView controller instance |
| `_isLoading` | Controls progress indicator visibility |
| `_hasCompleted` | Prevents duplicate result callbacks |

### Completion Guard

The `_hasCompleted` flag ensures the callback is only invoked once, even if multiple events fire (e.g., user closes during redirect):

```dart
void _handleRedirect(String url) {
  if (_hasCompleted) return;  // Guard against duplicate calls
  _hasCompleted = true;
  
  // ... parse and complete
}

void _handleClose() {
  if (_hasCompleted) return;  // Only cancel if not already completed
  _hasCompleted = true;
  
  widget.onComplete(const OAuthResult.cancelled());
  _closeWebView();
}
```

---

## Redirect Handling

### Navigation Interception

The `NavigationDelegate` intercepts all navigation requests before they complete:

```dart
NavigationDelegate(
  onNavigationRequest: (NavigationRequest request) {
    final url = request.url;

    // Check if this is our OAuth callback
    if (url.startsWith(widget.redirectUri)) {
      _handleRedirect(url);
      return NavigationDecision.prevent;  // Stop navigation
    }

    return NavigationDecision.navigate;  // Allow navigation
  },
)
```

### URL Parsing

```dart
void _handleRedirect(String url) {
  if (_hasCompleted) return;
  _hasCompleted = true;

  try {
    final uri = Uri.parse(url);
    
    final code = uri.queryParameters['code'];
    final state = uri.queryParameters['state'];
    final error = uri.queryParameters['error'];
    final errorDescription = uri.queryParameters['error_description'];

    if (error != null) {
      // Provider denied authorization or error occurred
      _completeWithError(
        errorDescription ?? 'Authorization failed: $error',
      );
    } else if (code != null) {
      // Success - authorization code received
      _completeWithSuccess(code, state);
    } else {
      // Malformed callback
      _completeWithError('Invalid callback URL: missing code parameter');
    }
  } catch (e) {
    _completeWithError('Failed to parse callback URL: $e');
  }
}
```

### Redirect URI Patterns

| Provider | Redirect URI | Example Callback |
|----------|--------------|------------------|
| **Trakt** | `milo://oauth/trakt` | `milo://oauth/trakt?code=abc123&state=xyz` |
| **AniList** | `milo://oauth/anilist` | `milo://oauth/anilist?code=def456` |

---

## Provider-Specific URLs

### Trakt OAuth

**Authorization URL Format:**
```
https://trakt.tv/oauth/authorize
  ?client_id={client_id}
  &redirect_uri=milo://oauth/trakt
  &response_type=code
  &state={random_state}
```

**Backend Endpoint:**
```dart
// Get auth URL from backend
final response = await dio.get('/providers/trakt/auth-url');
final authUrl = response.data['authUrl'];
final state = response.data['state'];
```

**Callback Format:**
```
milo://oauth/trakt?code=abc123&state=xyz
```

### AniList OAuth

**Authorization URL Format:**
```
https://anilist.co/api/v2/oauth/authorize
  ?client_id={client_id}
  &redirect_uri=milo://oauth/anilist
  &response_type=code
```

**Backend Endpoint:**
```dart
// Get auth URL from backend
final response = await dio.get('/providers/anilist/auth-url');
final authUrl = response.data['authUrl'];
```

**Callback Format:**
```
milo://oauth/anilist?code=def456
```

---

## Error Handling

### Error Types

```dart
/// WebView resource errors that should trigger failure
void _handleWebResourceError(WebResourceError error) {
  debugPrint('WebView error: ${error.description}');
  
  // Only fail on critical errors
  if (error.errorType == WebResourceErrorType.hostLookup ||
      error.errorType == WebResourceErrorType.timeout ||
      error.errorType == WebResourceErrorType.connect) {
    _completeWithError('Network error: ${error.description}');
  }
  
  // Ignore non-critical errors (e.g., image load failures, JS errors)
}
```

### Error Scenarios

| Scenario | Detection | Result |
|----------|-----------|--------|
| **Network unavailable** | `WebResourceError.hostLookup` | `OAuthResult.error("Network error")` |
| **Request timeout** | `WebResourceError.timeout` | `OAuthResult.error("Network error")` |
| **User denied auth** | Redirect with `?error=access_denied` | `OAuthResult.error("User denied access")` |
| **Invalid client** | Redirect with `?error=invalid_client` | `OAuthResult.error("Authorization failed")` |
| **User closed WebView** | `_handleClose()` called | `OAuthResult.cancelled()` |
| **Malformed callback** | Missing `code` parameter | `OAuthResult.error("Invalid callback URL")` |

### Provider Error Responses

**Trakt Error Example:**
```
milo://oauth/trakt?error=access_denied&error_description=The+user+denied+access
```

**AniList Error Example:**
```
milo://oauth/anilist?error=invalid_request&error_description=Invalid+client_id
```

---

## Usage

### Opening OAuth WebView

```dart
import 'package:flutter/material.dart';
import 'package:milo/features/providers/presentation/oauth_webview.dart';

class SettingsScreen extends StatelessWidget {
  Future<void> _connectTrakt(BuildContext context) async {
    try {
      // 1. Get auth URL from backend
      final response = await ref.read(apiClientProvider).get(
        '/providers/trakt/auth-url',
      );
      
      final authUrl = response.data['authUrl'] as String;
      final state = response.data['state'] as String?;

      // 2. Open OAuth WebView
      if (!context.mounted) return;
      
      final result = await Navigator.of(context).push<OAuthResult>(
        MaterialPageRoute(
          fullscreenDialog: true,
          builder: (context) => OAuthWebView(
            providerName: 'Trakt',
            authUrl: authUrl,
            redirectUri: 'milo://oauth/trakt',
            onComplete: (result) {
              // Result is returned via onComplete callback
              // Navigator.pop() is called automatically by OAuthWebView
            },
          ),
        ),
      );

      // 3. Handle result
      if (!context.mounted) return;
      
      result?.when(
        success: (code, stateParam) async {
          // Exchange code for tokens via backend
          await _exchangeCodeForTokens('trakt', code, stateParam);
          
          if (context.mounted) {
            _showSuccessToast(context, 'Trakt connected successfully');
          }
        },
        cancelled: () {
          // User closed WebView - no action needed
          debugPrint('Trakt OAuth cancelled');
        },
        error: (message, error) {
          if (context.mounted) {
            _showErrorToast(context, 'Failed to connect: $message');
          }
        },
      );
    } catch (e) {
      if (context.mounted) {
        _showErrorToast(context, 'Failed to start OAuth: $e');
      }
    }
  }

  Future<void> _exchangeCodeForTokens(
    String provider,
    String code,
    String? state,
  ) async {
    final response = await ref.read(apiClientProvider).post(
      '/providers/$provider/callback',
      data: {
        'code': code,
        if (state != null) 'state': state,
      },
    );

    // Backend exchanges code and stores tokens
    // Returns connection status
    final connected = response.data['connected'] as bool;
    final username = response.data['username'] as String?;

    if (connected) {
      // Update provider connection state
      await ref.read(providerConnectionsProvider.notifier).refresh();
    }
  }
}
```

### Alternative Pattern: Using onComplete Directly

For simpler flows, handle the result directly in the callback:

```dart
void _connectAniList(BuildContext context) async {
  final authUrl = await _getAuthUrl('anilist');
  
  if (!context.mounted) return;
  
  Navigator.of(context).push(
    MaterialPageRoute(
      fullscreenDialog: true,
      builder: (context) => OAuthWebView(
        providerName: 'AniList',
        authUrl: authUrl,
        redirectUri: 'milo://oauth/anilist',
        onComplete: (result) async {
          // Handle result directly in callback
          await result.when(
            success: (code, state) async {
              await _exchangeCodeForTokens('anilist', code, state);
              _showSuccessToast(context, 'AniList connected');
            },
            cancelled: () {
              debugPrint('AniList OAuth cancelled');
            },
            error: (message, error) {
              _showErrorToast(context, message);
            },
          );
        },
      ),
    ),
  );
}
```

---

## Integration with Settings Screen

### Provider Connection UI

From Settings screen, user taps "Connect Trakt" or "Connect AniList":

```dart
// In settings_screen.dart
ListTile(
  leading: Icon(Icons.movie, color: MiloColors.primary),
  title: Text('Trakt', style: MiloTextStyles.bodyMedium),
  subtitle: _isTraktConnected
      ? Text('Connected as @username', style: MiloTextStyles.bodySmall)
      : Text('Not connected', style: MiloTextStyles.bodySmall),
  trailing: _isTraktConnected
      ? TextButton(
          onPressed: () => _disconnectTrakt(context),
          child: Text('Disconnect'),
        )
      : OutlinedButton(
          onPressed: () => _connectTrakt(context),
          child: Text('Connect'),
        ),
)
```

### Full Integration Flow

```
┌─────────────────────────────────────────────────────────────────────┐
│                   OAuth Integration Flow                             │
│                                                                     │
│  Settings Screen                                                    │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │  Provider Connections                                        │   │
│  │  ┌──────────────────────────────────────────────────────┐   │   │
│  │  │  Trakt              [Connect] ←─ User taps           │   │   │
│  │  └──────────────────────────────────────────────────────┘   │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                              ↓                                      │
│  Backend API                                                        │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │  GET /providers/trakt/auth-url                              │   │
│  │  → {authUrl, state}                                         │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                              ↓                                      │
│  OAuth WebView (Full-screen modal)                                 │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │  ✕              Connect Trakt                               │   │
│  │  ───────────────────────────────────────────────────────    │   │
│  │                                                             │   │
│  │  [Trakt Authorization Page]                                │   │
│  │  User logs in → Authorizes Milo                            │   │
│  │                                                             │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                              ↓                                      │
│  Redirect Intercepted                                               │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │  milo://oauth/trakt?code=abc123&state=xyz                   │   │
│  │  → OAuthResult.success(code: "abc123")                      │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                              ↓                                      │
│  Backend Token Exchange                                             │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │  POST /providers/trakt/callback                             │   │
│  │  {code: "abc123", state: "xyz"}                             │   │
│  │  → {connected: true, username: "user123"}                   │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                              ↓                                      │
│  Settings Screen Updated                                            │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │  Trakt    Connected as @user123    [Disconnect]             │   │
│  │  ✓ Success toast: "Trakt connected successfully"           │   │
│  └─────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────┘
```

---

## Theming & Design Tokens

### Colors

```dart
// Scaffold background
backgroundColor: MiloColors.surface  // #0E0E0E

// AppBar
backgroundColor: MiloColors.surface  // #0E0E0E
elevation: 0

// Close button
color: MiloColors.onSurface  // #FFFFFF

// Progress indicator
backgroundColor: MiloColors.surfaceContainerLow  // #131313
valueColor: MiloColors.primary  // #84ADFF

// WebView background
backgroundColor: Color(0xFF0E0E0E)  // Matches surface
```

### Typography

```dart
// AppBar title
GoogleFonts.manrope(
  fontSize: 18,
  fontWeight: FontWeight.w600,  // Semi-bold
  color: MiloColors.onSurface,
)
```

### Layout

| Element | Specification |
|---------|---------------|
| AppBar height | 56px (default) |
| Progress height | 4px |
| Close button size | 24px icon |
| Title alignment | Center |

---

## Accessibility

### Semantics

```dart
AppBar(
  leading: IconButton(
    icon: const Icon(Icons.close),
    onPressed: _handleClose,
    tooltip: 'Close',  // Screen reader label
  ),
  title: Semantics(
    header: true,
    label: 'Connect ${widget.providerName}',
    child: Text('Connect ${widget.providerName}'),
  ),
)
```

### Touch Targets

| Element | Size | Notes |
|---------|------|-------|
| Close button | 48×48px | Meets WCAG 2.1 minimum |

### Screen Reader Support

```dart
// Announce loading state changes
if (_isLoading)
  Semantics(
    label: 'Loading authorization page',
    liveRegion: true,
    child: LinearProgressIndicator(...),
  )
```

---

## Testing Considerations

### Unit Tests

```dart
// test/features/providers/oauth_result_test.dart

void main() {
  group('OAuthResult', () {
    test('success result contains code and state', () {
      const result = OAuthResult.success(
        code: 'abc123',
        state: 'xyz',
      );

      expect(result, isA<OAuthSuccess>());
      result.when(
        success: (code, state) {
          expect(code, 'abc123');
          expect(state, 'xyz');
        },
        cancelled: () => fail('Should be success'),
        error: (_, __) => fail('Should be success'),
      );
    });

    test('cancelled result has no data', () {
      const result = OAuthResult.cancelled();
      expect(result, isA<OAuthCancelled>());
    });

    test('error result contains message', () {
      const result = OAuthResult.error(message: 'Network error');
      
      result.when(
        success: (_, __) => fail('Should be error'),
        cancelled: () => fail('Should be error'),
        error: (message, error) {
          expect(message, 'Network error');
        },
      );
    });
  });
}
```

### Widget Tests

```dart
// test/features/providers/oauth_webview_test.dart

void main() {
  testWidgets('displays correct title for provider', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: OAuthWebView(
          providerName: 'Trakt',
          authUrl: 'https://example.com/auth',
          redirectUri: 'milo://oauth/trakt',
          onComplete: (_) {},
        ),
      ),
    );

    expect(find.text('Connect Trakt'), findsOneWidget);
  });

  testWidgets('shows progress indicator while loading', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: OAuthWebView(
          providerName: 'Trakt',
          authUrl: 'https://example.com/auth',
          redirectUri: 'milo://oauth/trakt',
          onComplete: (_) {},
        ),
      ),
    );

    // Initially loading
    expect(find.byType(LinearProgressIndicator), findsOneWidget);
  });

  testWidgets('calls onComplete with cancelled on close', (tester) async {
    OAuthResult? result;

    await tester.pumpWidget(
      MaterialApp(
        home: OAuthWebView(
          providerName: 'Trakt',
          authUrl: 'https://example.com/auth',
          redirectUri: 'milo://oauth/trakt',
          onComplete: (r) => result = r,
        ),
      ),
    );

    // Tap close button
    await tester.tap(find.byIcon(Icons.close));
    await tester.pumpAndSettle();

    expect(result, isA<OAuthCancelled>());
  });
}
```

### Integration Tests

```dart
// integration_test/oauth_flow_test.dart

void main() {
  group('OAuth Flow', () {
    testWidgets('successful Trakt connection', (tester) async {
      // Set up mock server to return auth URL
      final mockServer = MockServer();
      mockServer.enqueue(
        path: '/providers/trakt/auth-url',
        response: {
          'authUrl': 'https://trakt.tv/oauth/authorize?...',
          'state': 'test-state',
        },
      );

      await tester.pumpWidget(const MyApp());
      
      // Navigate to settings
      await tester.tap(find.text('Settings'));
      await tester.pumpAndSettle();

      // Tap Connect Trakt
      await tester.tap(find.text('Connect'));
      await tester.pumpAndSettle();

      // WebView should open
      expect(find.text('Connect Trakt'), findsOneWidget);
      expect(find.byType(WebViewWidget), findsOneWidget);

      // Simulate successful redirect (this requires WebView mocking)
      // In real integration tests, you'd intercept the WebView navigation
    });
  });
}
```

---

## File Structure

```
lib/features/providers/
├── data/
│   ├── provider_repository.dart        # Provider connection API calls
│   └── models/
│       └── provider_connection.dart    # Connection status model
│
├── domain/
│   └── providers.dart                  # Provider enum/constants
│
└── presentation/
    ├── oauth_webview.dart              # OAuthWebView widget (this file)
    ├── oauth_result.dart               # OAuthResult sealed class
    ├── oauth_result.freezed.dart       # Generated freezed code
    └── settings/
        └── provider_connections.dart   # Settings UI for connections
```

---

## Dependencies

### Required Packages

```yaml
# pubspec.yaml
dependencies:
  # WebView
  webview_flutter: ^4.4.0
  
  # State management
  flutter_riverpod: ^2.5.0
  
  # Immutable models
  freezed_annotation: ^2.4.0
  
  # Typography
  google_fonts: ^6.1.0
  
  # HTTP client
  dio: ^5.4.0

dev_dependencies:
  # Code generation
  freezed: ^2.4.0
  build_runner: ^2.4.0
```

### Platform Configuration

**Android (`android/app/src/main/AndroidManifest.xml`):**

```xml
<!-- Handle OAuth redirect URIs -->
<activity
    android:name=".MainActivity"
    android:launchMode="singleTask">
    <intent-filter>
        <action android:name="android.intent.action.VIEW" />
        <category android:name="android.intent.category.DEFAULT" />
        <category android:name="android.intent.category.BROWSABLE" />
        
        <!-- Trakt OAuth callback -->
        <data
            android:scheme="milo"
            android:host="oauth"
            android:pathPrefix="/trakt" />
        
        <!-- AniList OAuth callback -->
        <data
            android:scheme="milo"
            android:host="oauth"
            android:pathPrefix="/anilist" />
    </intent-filter>
</activity>
```

**iOS (`ios/Runner/Info.plist`):**

```xml
<key>CFBundleURLTypes</key>
<array>
    <dict>
        <key>CFBundleTypeRole</key>
        <string>Editor</string>
        <key>CFBundleURLSchemes</key>
        <array>
            <string>milo</string>
        </array>
    </dict>
</array>
```

---

## Security Considerations

### State Parameter

The `state` parameter prevents CSRF attacks during OAuth:

```dart
// Backend generates state and stores in session
final response = await dio.get('/providers/trakt/auth-url');
final state = response.data['state'];  // Random UUID

// After redirect, backend verifies state matches
await dio.post('/providers/trakt/callback', data: {
  'code': code,
  'state': state,  // Must match server-side session
});
```

### HTTPS Enforcement

```dart
// WebView should only load HTTPS URLs for auth pages
void _initializeController() {
  _controller = WebViewController()
    ..setJavaScriptMode(JavaScriptMode.unrestricted)
    ..setNavigationDelegate(
      NavigationDelegate(
        onNavigationRequest: (request) {
          // Verify HTTPS for auth pages (redirect uses custom scheme)
          if (!request.url.startsWith('http')) {
            return NavigationDecision.navigate;
          }
          
          final uri = Uri.parse(request.url);
          if (uri.scheme != 'https') {
            debugPrint('Warning: Non-HTTPS OAuth URL: ${request.url}');
          }
          
          return NavigationDecision.navigate;
        },
      ),
    );
}
```

### Token Handling

**Never store tokens in the mobile app.**

```dart
// ✅ Correct: Backend stores tokens, app only gets connection status
final response = await dio.post('/providers/trakt/callback', data: {
  'code': code,
  'state': state,
});

final connected = response.data['connected'];  // boolean
final username = response.data['username'];     // display name

// ❌ Incorrect: Don't receive or store access tokens in app
// final accessToken = response.data['access_token'];  // NO!
```

---

## Performance Considerations

### WebView Initialization

WebView initialization can be slow on first load. Consider:

```dart
// Pre-warm WebView engine on app start (optional optimization)
class AppInitializer {
  static Future<void> initialize() async {
    // Other initialization...
    
    // Pre-warm WebView
    if (Platform.isAndroid) {
      await WebViewPlatform.instance?.clearCookies();
    }
  }
}
```

### Memory Management

```dart
class _OAuthWebViewState extends State<OAuthWebView> {
  late final WebViewController _controller;

  @override
  void dispose() {
    // WebView controller is automatically disposed
    // No manual cleanup needed
    super.dispose();
  }
}
```

---

## Troubleshooting

### Common Issues

| Issue | Cause | Solution |
|-------|-------|----------|
| Redirect not intercepted | URL doesn't match `redirectUri` | Verify exact match including scheme, host, path |
| WebView blank screen | HTTPS/CORS issue | Check browser console, verify auth URL is valid |
| Callback never fires | Navigation blocked | Ensure `NavigationDecision.prevent` is returned |
| Duplicate callbacks | No completion guard | Use `_hasCompleted` flag to prevent duplicates |
| "Access denied" error | User clicked "Cancel" on provider page | Expected - return `OAuthResult.error()` |

### Debug Logging

```dart
NavigationDelegate(
  onNavigationRequest: (request) {
    debugPrint('Navigation: ${request.url}');
    
    if (request.url.startsWith(widget.redirectUri)) {
      debugPrint('Redirect intercepted!');
      _handleRedirect(request.url);
      return NavigationDecision.prevent;
    }
    
    return NavigationDecision.navigate;
  },
  onPageStarted: (url) {
    debugPrint('Page started: $url');
    setState(() => _isLoading = true);
  },
  onPageFinished: (url) {
    debugPrint('Page finished: $url');
    setState(() => _isLoading = false);
  },
  onWebResourceError: (error) {
    debugPrint('WebView error: ${error.errorType} - ${error.description}');
  },
)
```

---

## Future Enhancements

### Potential Improvements

| Enhancement | Description | Priority |
|-------------|-------------|----------|
| Cookie clearing | Clear provider cookies before auth for fresh login | Medium |
| User agent customization | Set custom UA for provider compatibility | Low |
| JavaScript injection | Inject code to auto-fill forms (advanced) | Low |
| Deep link handling | Handle deep links that bypass WebView | Medium |
| Connection timeout | Close WebView after X minutes of inactivity | Low |

### Cookie Management

```dart
// Clear cookies before OAuth to force fresh login
Future<void> _clearProviderCookies() async {
  if (Platform.isAndroid) {
    await WebViewCookieManager().clearCookies();
  }
}

// Call before opening WebView
await _clearProviderCookies();
Navigator.push(...);
```

---

## Related Documentation

- [SCREENS.md Section 10.2](../../SCREENS.md#102-provider-oauth-webview) - Design specification
- [MOBILE.md Section 9](../../../MOBILE.md#9-provider-oauth) - OAuth architecture
- [Provider Connections Settings](./PROVIDER_CONNECTIONS.md) - Settings UI integration
- [Design System](../../../DESIGN.md) - Color and typography tokens
