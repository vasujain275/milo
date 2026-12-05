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
                    Card(
                      color: MiloColors.surfaceContainerLow,
                      child: Padding(
                        padding: const EdgeInsets.all(14),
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
                    ..._controls(state, controller),
                  ],
                ),
              ),
            ),
          ),
        ),
      );
    }

    final ready = state.phase == InstancePhase.signIn;
    final needsInstance =
        state.phase == InstancePhase.entry ||
        state.phase == InstancePhase.connecting;
    final status = switch (state.phase) {
      InstancePhase.startingSignIn => 'Opening SIMKL…',
      InstancePhase.waitingForBrowser =>
        'Finish signing in in your browser, then return to Milo.',
      InstancePhase.sessionUnavailable => 'Could not check your session',
      InstancePhase.restoring ||
      InstancePhase.savingSession ||
      InstancePhase.checkingSession => 'Checking your Milo session…',
      _ => null,
    };

    return Scaffold(
      resizeToAvoidBottomInset: false,
      body: Stack(
        fit: StackFit.expand,
        children: [
          const SignInPosters(),
          SafeArea(
            maintainBottomViewPadding: true,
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
                          AnimatedSwitcher(
                            duration: _motion(context),
                            switchInCurve: Curves.easeOutCubic,
                            child: Column(
                              key: ValueKey((ready, needsInstance, status)),
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                if (status != null)
                                  Text(status, textAlign: TextAlign.center),
                                if (state.message case final message?
                                    when !needsInstance)
                                  Padding(
                                    padding: const EdgeInsets.only(bottom: 12),
                                    child: Semantics(
                                      liveRegion: true,
                                      child: Text(
                                        message,
                                        textAlign: TextAlign.center,
                                        style: theme.textTheme.bodySmall,
                                      ),
                                    ),
                                  ),
                                if (needsInstance)
                                  _primary(
                                    'Connect to Milo',
                                    () => _openAccessDialog(controller),
                                    glow: true,
                                  )
                                else if (ready) ...[
                                  _primary(
                                    'Continue with SIMKL',
                                    state.setupRequired
                                        ? () => _openAccessDialog(
                                            controller,
                                            credential: true,
                                          )
                                        : () => controller.signIn(),
                                    glow: true,
                                  ),
                                  const SizedBox(height: 8),
                                  Wrap(
                                    alignment: WrapAlignment.center,
                                    spacing: 8,
                                    children: [
                                      if (!state.setupRequired)
                                        _secondary(
                                          'Use invite code',
                                          () => _openAccessDialog(
                                            controller,
                                            credential: true,
                                          ),
                                        ),
                                      _secondary('Change instance', () {
                                        _instance.text = state.instance!.origin;
                                        _openAccessDialog(controller);
                                      }),
                                    ],
                                  ),
                                ] else
                                  ..._controls(state, controller),
                              ],
                            ),
                          ),
                          const SizedBox(height: 56),
                        ],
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

  Duration _motion(BuildContext context) =>
      MediaQuery.disableAnimationsOf(context)
      ? Duration.zero
      : const Duration(milliseconds: 220);

  Widget _primary(String label, VoidCallback? onPressed, {bool glow = false}) =>
      DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(32),
          boxShadow: [
            if (glow) const BoxShadow(color: Color(0x360070EA), blurRadius: 20),
          ],
        ),
        child: FilledButton(
          onPressed: onPressed,
          style: FilledButton.styleFrom(
            backgroundColor: MiloColors.onSurface,
            foregroundColor: MiloColors.surface,
            minimumSize: const Size.fromHeight(54),
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 14),
            shape: const StadiumBorder(),
            textStyle: const TextStyle(
              fontFamily: 'Manrope',
              fontWeight: FontWeight.w800,
              fontSize: 15,
            ),
          ),
          child: Text(label, textAlign: TextAlign.center),
        ),
      );

  Widget _secondary(String label, VoidCallback? onPressed) => TextButton(
    onPressed: onPressed,
    style: TextButton.styleFrom(
      foregroundColor: MiloColors.onSurfaceVariant,
      minimumSize: const Size(48, 48),
    ),
    child: Text(label, textAlign: TextAlign.center),
  );

  Future<void> _openAccessDialog(
    InstanceController controller, {
    bool credential = false,
  }) async {
    final setup =
        credential && ref.read(instanceControllerProvider).setupRequired;
    final input = credential ? (setup ? _setup : _invite) : _instance;
    await showGeneralDialog<void>(
      context: context,
      barrierColor: MiloColors.scrim,
      transitionDuration: _motion(context),
      transitionBuilder: (_, animation, _, child) {
        final curve = animation.drive(CurveTween(curve: Curves.easeOutCubic));
        return FadeTransition(
          opacity: curve,
          child: ScaleTransition(
            scale: Tween(begin: 0.96, end: 1.0).animate(curve),
            child: child,
          ),
        );
      },
      pageBuilder: (_, _, _) => Consumer(
        builder: (context, ref, _) {
          final state = ref.watch(instanceControllerProvider);
          final busy = state.phase == InstancePhase.connecting;
          final theme = Theme.of(context);
          final navigator = Navigator.of(context);
          Future<void> submit() async {
            if (busy) return;
            if (credential && input.text.trim().isEmpty) return;
            FocusScope.of(context).unfocus();
            if (credential) {
              final value = setup ? input.text : input.text.trim();
              navigator.pop();
              await controller.signIn(
                setupCredential: setup ? value : null,
                inviteCode: setup ? null : value,
              );
            } else {
              await controller.connect(input.text);
              if (context.mounted &&
                  ref.read(instanceControllerProvider).phase ==
                      InstancePhase.signIn) {
                navigator.pop();
              }
            }
          }

          final fieldBorder = OutlineInputBorder(
            borderRadius: BorderRadius.circular(16),
            borderSide: const BorderSide(color: MiloColors.outlineVariant),
          );

          return PopScope(
            canPop: !busy,
            child: Dialog(
              backgroundColor: Colors.transparent,
              insetPadding: const EdgeInsets.symmetric(
                horizontal: 20,
                vertical: 24,
              ),
              child: Container(
                constraints: const BoxConstraints(maxWidth: 384),
                decoration: BoxDecoration(
                  color: MiloColors.surfaceContainerLow,
                  borderRadius: BorderRadius.circular(32),
                  border: Border.all(color: MiloColors.outlineVariant),
                  gradient: const RadialGradient(
                    center: Alignment.topCenter,
                    radius: .82,
                    colors: [Color(0xFF1B202B), MiloColors.surfaceContainerLow],
                  ),
                ),
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(22, 26, 22, 12),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Center(
                        child: ExcludeSemantics(
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Flexible(
                                child: Text(
                                  'milo',
                                  style: theme.textTheme.headlineSmall
                                      ?.copyWith(
                                        fontWeight: FontWeight.w800,
                                        letterSpacing: 2.4,
                                      ),
                                ),
                              ),
                              const SizedBox(width: 7),
                              Container(
                                width: 6,
                                height: 6,
                                decoration: const BoxDecoration(
                                  shape: BoxShape.circle,
                                  color: MiloColors.primary,
                                  boxShadow: [
                                    BoxShadow(
                                      color: Color(0x5584ADFF),
                                      blurRadius: 10,
                                    ),
                                  ],
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                      const SizedBox(height: 20),
                      Text(
                        credential
                            ? (setup ? 'Set up Milo' : 'Join with an invite')
                            : 'Your Milo server',
                        textAlign: TextAlign.center,
                        style: theme.textTheme.titleLarge?.copyWith(
                          fontWeight: FontWeight.w800,
                        ),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        credential
                            ? (setup
                                  ? 'Use the credential from your server setup to create the first admin.'
                                  : 'Use the invite code your Milo admin shared.')
                            : 'Connect using your server’s HTTPS address.',
                        textAlign: TextAlign.center,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: MiloColors.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 24),
                      TextField(
                        controller: input,
                        enabled: !busy,
                        decoration: InputDecoration(
                          labelText: credential
                              ? (setup ? 'Setup credential' : 'Invite code')
                              : 'Instance URL',
                          hintText: credential
                              ? null
                              : 'https://your-server.example',
                          prefixIcon: Icon(
                            credential
                                ? Icons.key_outlined
                                : Icons.link_rounded,
                            size: 20,
                          ),
                          prefixIconColor: MiloColors.primary,
                          filled: true,
                          fillColor: MiloColors.surface,
                          enabledBorder: fieldBorder,
                          disabledBorder: fieldBorder,
                          focusedBorder: fieldBorder.copyWith(
                            borderSide: const BorderSide(
                              color: MiloColors.primary,
                            ),
                          ),
                        ),
                        keyboardType: credential
                            ? TextInputType.text
                            : TextInputType.url,
                        obscureText: credential,
                        autocorrect: false,
                        enableSuggestions: false,
                        textInputAction: TextInputAction.go,
                        onSubmitted: (_) => submit(),
                      ),
                      if (!credential &&
                          state.phase == InstancePhase.entry &&
                          state.message != null) ...[
                        const SizedBox(height: 12),
                        Semantics(
                          liveRegion: true,
                          child: Text(
                            state.message!,
                            textAlign: TextAlign.center,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: MiloColors.error,
                            ),
                          ),
                        ),
                      ],
                      const SizedBox(height: 18),
                      ListenableBuilder(
                        listenable: input,
                        builder: (context, _) => _primary(
                          credential
                              ? 'Open SIMKL'
                              : busy
                              ? 'Connecting…'
                              : 'Connect',
                          busy || (credential && input.text.trim().isEmpty)
                              ? null
                              : submit,
                        ),
                      ),
                      _secondary('Cancel', busy ? null : () => navigator.pop()),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
    if (mounted && credential) input.clear();
  }

  List<Widget> _controls(InstanceState state, InstanceController controller) {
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
      case InstancePhase.signIn:
        return const [];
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
          Center(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: MiloColors.surfaceContainer,
                borderRadius: BorderRadius.circular(20),
                border: Border.all(color: MiloColors.outlineVariant),
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 12,
                  vertical: 6,
                ),
                child: Text(
                  state.role == 'admin' ? 'Instance Admin' : 'Instance Member',
                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: MiloColors.onSurfaceVariant,
                    letterSpacing: 1.1,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
            ),
          ),
          const SizedBox(height: 12),
          Material(
            color: MiloColors.surfaceContainerLow,
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(20),
              side: const BorderSide(color: MiloColors.outlineVariant),
            ),
            clipBehavior: Clip.antiAlias,
            child: Column(
              children: [
                _profileAction(
                  Icons.local_movies_outlined,
                  'Library',
                  busy ? null : () => context.go('/library'),
                  emphasized: true,
                ),
                const Divider(height: 1, indent: 54, endIndent: 16),
                _profileAction(
                  Icons.tune_rounded,
                  'Taste memory',
                  busy ? null : () => context.push('/taste-memory'),
                ),
                if (state.role == 'admin') ...[
                  const Divider(height: 1, indent: 54, endIndent: 16),
                  _profileAction(
                    Icons.settings_outlined,
                    'Settings',
                    busy ? null : () => context.push('/settings'),
                  ),
                ],
                const Divider(height: 1, indent: 54, endIndent: 16),
                _profileAction(
                  Icons.logout_rounded,
                  busy ? 'Signing out…' : 'Sign out',
                  busy ? null : controller.signOut,
                  destructive: true,
                ),
              ],
            ),
          ),
        ];
      case InstancePhase.restoring:
      case InstancePhase.startingSignIn:
      case InstancePhase.savingSession:
      case InstancePhase.checkingSession:
        return [progress];
    }
  }

  Widget _profileAction(
    IconData icon,
    String label,
    VoidCallback? onTap, {
    bool emphasized = false,
    bool destructive = false,
  }) => InkWell(
    onTap: onTap,
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      child: Row(
        children: [
          Icon(
            icon,
            size: 21,
            color: destructive
                ? MiloColors.error
                : emphasized
                ? MiloColors.primary
                : MiloColors.onSurfaceVariant,
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Text(
              label,
              style: Theme.of(context).textTheme.titleSmall?.copyWith(
                color: destructive ? MiloColors.error : MiloColors.onSurface,
                fontWeight: emphasized ? FontWeight.w700 : null,
              ),
            ),
          ),
          Icon(
            Icons.arrow_forward_ios_rounded,
            size: 14,
            color: MiloColors.onSurfaceVariant.withValues(alpha: 0.7),
          ),
        ],
      ),
    ),
  );
}
