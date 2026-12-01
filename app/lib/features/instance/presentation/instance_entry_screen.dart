import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/shell/milo_bottom_nav.dart';
import '../../../app/shell/milo_top_bar.dart';
import '../../../app/theme/colors.dart';
import '../controller/instance_controller.dart';
import 'sign_in_posters.dart';

class InstanceEntryScreen extends ConsumerStatefulWidget {
  const InstanceEntryScreen({super.key});

  @override
  ConsumerState<InstanceEntryScreen> createState() =>
      _InstanceEntryScreenState();
}

class _InstanceEntryScreenState extends ConsumerState<InstanceEntryScreen>
    with WidgetsBindingObserver {
  final _instance = TextEditingController();
  final _setup = TextEditingController();
  final _invite = TextEditingController();

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _instance.dispose();
    _setup.dispose();
    _invite.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState lifecycle) {
    if (lifecycle == AppLifecycleState.resumed &&
        ref.read(instanceControllerProvider).phase == InstancePhase.signedIn) {
      ref.read(instanceControllerProvider.notifier).checkSession();
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final state = ref.watch(instanceControllerProvider);
    final controller = ref.read(instanceControllerProvider.notifier);
    ref.listen(instanceControllerProvider, (previous, next) {
      if (_instance.text.isEmpty && next.instance != null) {
        _instance.text = next.instance!.origin;
      }
    });

    final isProfile =
        state.phase == InstancePhase.signedIn ||
        state.phase == InstancePhase.signingOut;
    if (isProfile) {
      return Scaffold(
        appBar: const MiloTopBar(),
        bottomNavigationBar: const MiloBottomNav(currentIndex: 3),
        body: SafeArea(
          top: false,
          child: Align(
            alignment: Alignment.topCenter,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 640),
              child: SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(20, 20, 20, 24),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text('Profile', style: theme.textTheme.headlineMedium),
                    const SizedBox(height: 20),
                    Card(
                      color: MiloColors.surfaceContainerLow,
                      child: Padding(
                        padding: const EdgeInsets.all(16),
                        child: Row(
                          children: [
                            CircleAvatar(
                              radius: 24,
                              backgroundColor: MiloColors.primary.withValues(
                                alpha: 0.16,
                              ),
                              child: const Icon(
                                Icons.person_outline,
                                color: MiloColors.onSurface,
                              ),
                            ),
                            const SizedBox(width: 14),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    'Connected to Milo',
                                    style: theme.textTheme.titleMedium,
                                  ),
                                  if (state.instance case final instance?)
                                    Text(
                                      instance.origin,
                                      style: theme.textTheme.bodySmall,
                                    ),
                                ],
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                    if (state.message case final message?) ...[
                      const SizedBox(height: 12),
                      Semantics(liveRegion: true, child: Text(message)),
                    ],
                    const SizedBox(height: 24),
                    Text('ACCOUNT', style: theme.textTheme.labelMedium),
                    const SizedBox(height: 10),
                    ..._controls(state, controller),
                  ],
                ),
              ),
            ),
          ),
        ),
      );
    }

    final (heading, detail) = switch (state.phase) {
      InstancePhase.restoring ||
      InstancePhase.restoreFailed => ('Your Milo instance', null),
      InstancePhase.entry || InstancePhase.connecting => (
        'Your Milo instance',
        'Enter the HTTPS address of your self-hosted Milo server.',
      ),
      InstancePhase.signIn => (
        state.setupRequired ? 'Set up Milo' : 'Sign in to Milo',
        state.instance?.origin,
      ),
      InstancePhase.startingSignIn => ('Opening SIMKL', state.instance?.origin),
      InstancePhase.waitingForBrowser => (
        'Waiting for SIMKL',
        'Finish signing in in your browser, then return to Milo.',
      ),
      InstancePhase.savingSession ||
      InstancePhase.checkingSession ||
      InstancePhase.sessionUnavailable => (
        'Checking your Milo session',
        state.instance?.origin,
      ),
      InstancePhase.signedIn ||
      InstancePhase.signingOut => ('Connected to Milo', state.instance?.origin),
    };

    return Scaffold(
      resizeToAvoidBottomInset: false,
      body: Stack(
        fit: StackFit.expand,
        children: [
          const SignInPosters(),
          SafeArea(
            child: Padding(
              padding: EdgeInsets.only(
                bottom: MediaQuery.viewInsetsOf(context).bottom,
              ),
              child: LayoutBuilder(
                builder: (context, constraints) => SingleChildScrollView(
                  padding: const EdgeInsets.symmetric(horizontal: 24),
                  child: Center(
                    child: ConstrainedBox(
                      constraints: BoxConstraints(
                        minHeight: constraints.maxHeight,
                        maxWidth: 432,
                      ),
                      child: IntrinsicHeight(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            const Spacer(flex: 3),
                            const SizedBox(height: 24),
                            const Text(
                              'milo',
                              textAlign: TextAlign.center,
                              style: TextStyle(
                                fontFamily: 'Manrope',
                                fontSize: 56,
                                fontWeight: FontWeight.w700,
                                color: MiloColors.onSurface,
                                letterSpacing: 4,
                                height: 1,
                              ),
                            ),
                            const SizedBox(height: 12),
                            const Text(
                              'YOUR CINEMATIC COMPANION',
                              textAlign: TextAlign.center,
                              style: TextStyle(
                                fontFamily: 'Inter',
                                fontSize: 10,
                                fontWeight: FontWeight.w500,
                                color: MiloColors.onSurfaceVariant,
                                letterSpacing: 2,
                              ),
                            ),
                            const SizedBox(height: 36),
                            const Spacer(flex: 2),
                            Semantics(
                              header: true,
                              child: Text(
                                heading,
                                style: theme.textTheme.headlineSmall,
                              ),
                            ),
                            if (detail != null) ...[
                              const SizedBox(height: 8),
                              Text(
                                detail,
                                style: theme.textTheme.bodyMedium?.copyWith(
                                  color: theme.colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ],
                            if (state.message case final message?) ...[
                              const SizedBox(height: 12),
                              Semantics(liveRegion: true, child: Text(message)),
                            ],
                            const SizedBox(height: 16),
                            ..._controls(state, controller),
                            const SizedBox(height: 56),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  List<Widget> _controls(InstanceState state, InstanceController controller) {
    void connect() {
      FocusScope.of(context).unfocus();
      controller.connect(_instance.text);
    }

    void signIn() {
      FocusScope.of(context).unfocus();
      final credential = state.setupRequired ? _setup.text : null;
      final inviteCode = _invite.text.trim();
      _setup.clear();
      _invite.clear();
      controller.signIn(
        setupCredential: credential,
        inviteCode: inviteCode.isEmpty ? null : inviteCode,
      );
    }

    const progress = LinearProgressIndicator(semanticsLabel: 'Working');
    switch (state.phase) {
      case InstancePhase.restoreFailed:
        return [
          FilledButton(
            onPressed: controller.restore,
            child: const Text('Try again'),
          ),
          TextButton(
            onPressed: () async {
              await controller.clearSavedSignIn();
              if (mounted &&
                  ref.read(instanceControllerProvider).phase ==
                      InstancePhase.entry) {
                _instance.clear();
              }
            },
            child: const Text('Clear saved sign-in'),
          ),
        ];
      case InstancePhase.entry:
      case InstancePhase.connecting:
        final busy = state.phase == InstancePhase.connecting;
        return [
          TextField(
            controller: _instance,
            enabled: !busy,
            decoration: const InputDecoration(labelText: 'Instance URL'),
            keyboardType: TextInputType.url,
            textInputAction: TextInputAction.go,
            autocorrect: false,
            enableSuggestions: false,
            onSubmitted: (_) => connect(),
          ),
          const SizedBox(height: 12),
          FilledButton(
            onPressed: busy ? null : connect,
            child: Text(busy ? 'Connecting…' : 'Connect'),
          ),
        ];
      case InstancePhase.signIn:
        return [
          TextField(
            controller: state.setupRequired ? _setup : _invite,
            decoration: InputDecoration(
              labelText: state.setupRequired
                  ? 'Setup credential'
                  : 'Invite code (optional)',
              helperText: state.setupRequired
                  ? null
                  : 'Enter a code to join as a new member.',
              helperMaxLines: 2,
            ),
            obscureText: true,
            autocorrect: false,
            enableSuggestions: false,
            textInputAction: TextInputAction.go,
            onSubmitted: (_) => signIn(),
          ),
          const SizedBox(height: 12),
          FilledButton(
            onPressed: signIn,
            style: FilledButton.styleFrom(
              backgroundColor: MiloColors.onSurface,
              foregroundColor: MiloColors.surface,
              minimumSize: const Size.fromHeight(54),
            ),
            child: const Text('Continue with SIMKL'),
          ),
          TextButton(
            onPressed: () {
              _setup.clear();
              _invite.clear();
              _instance.text = state.instance!.origin;
              controller.changeInstance();
            },
            child: const Text('Change instance'),
          ),
        ];
      case InstancePhase.waitingForBrowser:
        return [
          progress,
          const SizedBox(height: 12),
          OutlinedButton(
            onPressed: controller.cancelSignIn,
            child: const Text('Cancel sign-in'),
          ),
        ];
      case InstancePhase.sessionUnavailable:
        return [
          FilledButton(
            onPressed: controller.checkSession,
            child: const Text('Try again'),
          ),
        ];
      case InstancePhase.signedIn:
      case InstancePhase.signingOut:
        final busy = state.phase == InstancePhase.signingOut;
        return [
          Text(state.role == 'admin' ? 'Instance Admin' : 'Instance Member'),
          const SizedBox(height: 12),
          FilledButton.tonal(
            onPressed: busy ? null : () => context.go('/library'),
            child: const Text('Library'),
          ),
          const SizedBox(height: 8),
          if (state.role == 'admin') ...[
            FilledButton.tonal(
              onPressed: busy ? null : () => context.push('/settings'),
              child: const Text('Settings'),
            ),
            const SizedBox(height: 8),
          ],
          OutlinedButton(
            onPressed: busy ? null : controller.signOut,
            child: Text(busy ? 'Signing out…' : 'Sign out'),
          ),
        ];
      case InstancePhase.restoring:
      case InstancePhase.startingSignIn:
      case InstancePhase.savingSession:
      case InstancePhase.checkingSession:
        return [progress];
    }
  }
}
