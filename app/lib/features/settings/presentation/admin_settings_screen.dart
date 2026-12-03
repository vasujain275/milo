import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';

final _settingsProvider = FutureProvider.autoDispose<AdminSettings>((ref) {
  ref.watch(
    instanceControllerProvider.select((state) => (state.instance, state.role)),
  );
  return ref
      .read(instanceControllerProvider.notifier)
      .administer((api, token) => api.adminSettings(token));
});

class AdminSettingsScreen extends ConsumerStatefulWidget {
  const AdminSettingsScreen({super.key});

  @override
  ConsumerState<AdminSettingsScreen> createState() =>
      _AdminSettingsScreenState();
}

class _AdminSettingsScreenState extends ConsumerState<AdminSettingsScreen> {
  bool _busy = false;
  String? _error;

  Future<void> _mutate<T>(
    Future<T> Function(InstanceApi, String) operation, {
    Future<void> Function(T)? onSuccess,
  }) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    final T result;
    try {
      result = await ref
          .read(instanceControllerProvider.notifier)
          .administer(operation);
    } on InstanceFailure catch (failure) {
      if (mounted) setState(() => _error = instanceFailureMessage(failure));
      return;
    } finally {
      if (mounted) setState(() => _busy = false);
    }
    if (!mounted) return;
    await onSuccess?.call(result);
    if (mounted) ref.invalidate(_settingsProvider);
  }

  Future<void> _showInvite(IssuedInvite invite) => showDialog<void>(
    context: context,
    animationStyle: _dialogMotion(context),
    builder: (dialogContext) => _AccessDialog(
      icon: Icons.key_rounded,
      title: 'Invite code',
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.surface,
              borderRadius: BorderRadius.circular(16),
            ),
            child: SelectableText(
              invite.code,
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
          const SizedBox(height: 12),
          Text(
            'Expires ${_date(invite.expiresAt)}. Save it before closing.',
            textAlign: TextAlign.center,
            style: Theme.of(context).textTheme.bodySmall,
          ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(dialogContext).pop(),
          child: const Text('Done'),
        ),
        FilledButton.icon(
          onPressed: () async {
            try {
              await Clipboard.setData(ClipboardData(text: invite.code));
              if (!dialogContext.mounted || !mounted) return;
              Navigator.of(dialogContext).pop();
              ScaffoldMessenger.of(context).showSnackBar(
                const SnackBar(content: Text('Invite code copied')),
              );
            } on PlatformException {
              if (!dialogContext.mounted || !mounted) return;
              ScaffoldMessenger.of(context).showSnackBar(
                const SnackBar(content: Text('Could not copy invite code.')),
              );
            }
          },
          icon: const Icon(Icons.copy_rounded, size: 16),
          label: const Text('Copy invite code'),
        ),
      ],
    ),
  );

  Future<void> _confirmRevocation({
    required String title,
    required String detail,
    required String label,
    required Future<void> Function() onConfirm,
  }) async {
    final confirmed = await showDialog<bool>(
      context: context,
      animationStyle: _dialogMotion(context),
      builder: (dialogContext) => _AccessDialog(
        icon: Icons.lock_outline_rounded,
        destructive: true,
        title: title,
        content: Text(
          detail,
          style: Theme.of(dialogContext).textTheme.bodyMedium,
          textAlign: TextAlign.center,
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            style: FilledButton.styleFrom(
              backgroundColor: Theme.of(dialogContext).colorScheme.error,
              foregroundColor: Theme.of(dialogContext).colorScheme.onError,
            ),
            child: Text(label),
          ),
        ],
      ),
    );
    if (confirmed == true && mounted) await onConfirm();
  }

  AnimationStyle _dialogMotion(BuildContext context) =>
      MediaQuery.disableAnimationsOf(context)
      ? AnimationStyle.noAnimation
      : const AnimationStyle(
          duration: Duration(milliseconds: 240),
          reverseDuration: Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          reverseCurve: Curves.easeInCubic,
        );

  String _date(DateTime value) {
    final local = value.toLocal();
    final strings = MaterialLocalizations.of(context);
    return '${strings.formatMediumDate(local)} · ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
  }

  String _memberName(AdminMember member) =>
      member.name.isEmpty ? 'Member ${_shortId(member.id)}' : member.name;

  String _shortId(String id) => id.length > 8 ? id.substring(0, 8) : id;

  Widget _section(String title, List<Widget> rows) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(4, 24, 4, 8),
        child: Semantics(
          header: true,
          child: Text(title, style: Theme.of(context).textTheme.titleMedium),
        ),
      ),
      Card(
        clipBehavior: Clip.antiAlias,
        child: Column(
          children: [
            for (var index = 0; index < rows.length; index++) ...[
              if (index > 0)
                Divider(
                  height: 1,
                  indent: 58,
                  endIndent: 16,
                  color: Theme.of(context).colorScheme.outlineVariant,
                ),
              rows[index],
            ],
          ],
        ),
      ),
    ],
  );

  Widget _entry(
    String title,
    IconData icon, {
    String? detail,
    String? status,
    IconButton? action,
  }) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final active = status == 'Active';
    return Padding(
      padding: EdgeInsets.fromLTRB(12, 9, action == null ? 14 : 6, 9),
      child: Row(
        children: [
          _AccessIcon(icon: icon, size: 36),
          const SizedBox(width: 11),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: theme.textTheme.titleSmall),
                if (detail != null) ...[
                  const SizedBox(height: 3),
                  Text(detail, style: theme.textTheme.bodySmall),
                ],
                if (status != null) ...[
                  const SizedBox(height: 5),
                  DecoratedBox(
                    decoration: BoxDecoration(
                      color: active
                          ? colors.primary.withValues(alpha: .12)
                          : colors.surfaceContainerHigh,
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 7,
                        vertical: 3,
                      ),
                      child: Text(
                        status,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: active
                              ? colors.primary
                              : colors.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
          if (action != null) ...[const SizedBox(width: 4), action],
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final settings = ref.watch(_settingsProvider);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Scaffold(
      appBar: AppBar(
        title: const Text('Member access'),
        actions: [
          IconButton(
            tooltip: 'Refresh settings',
            onPressed: _busy
                ? null
                : () {
                    setState(() => _error = null);
                    ref.invalidate(_settingsProvider);
                  },
            icon: const Icon(Icons.refresh, size: 21),
          ),
        ],
      ),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 560),
            child: ListView(
              padding: const EdgeInsets.fromLTRB(18, 12, 18, 24),
              children: [
                if (_error case final message?)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 12),
                    child: Semantics(
                      liveRegion: true,
                      child: Text(
                        message,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colors.error,
                        ),
                      ),
                    ),
                  ),
                if (_busy || settings.isLoading)
                  const LinearProgressIndicator(
                    semanticsLabel: 'Updating settings',
                  ),
                ...settings.when(
                  skipLoadingOnRefresh: false,
                  loading: () => <Widget>[],
                  error: (error, _) => [
                    const SizedBox(height: 16),
                    Semantics(
                      liveRegion: true,
                      child: Text(
                        error is InstanceFailure
                            ? instanceFailureMessage(error)
                            : 'Could not load settings. Try again.',
                      ),
                    ),
                  ],
                  data: (data) => [
                    DecoratedBox(
                      decoration: BoxDecoration(
                        borderRadius: BorderRadius.circular(24),
                        border: Border.all(color: colors.outlineVariant),
                        gradient: LinearGradient(
                          begin: Alignment.topLeft,
                          end: Alignment.bottomRight,
                          colors: [
                            Color.alphaBlend(
                              colors.primary.withValues(alpha: .11),
                              colors.surfaceContainerLow,
                            ),
                            colors.surfaceContainerLow,
                            colors.surfaceContainerLowest,
                          ],
                        ),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.all(18),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            const _AccessIcon(
                              icon: Icons.group_add_outlined,
                              size: 46,
                              accent: true,
                            ),
                            const SizedBox(height: 12),
                            Text(
                              'Invite someone',
                              style: theme.textTheme.headlineSmall?.copyWith(
                                fontWeight: FontWeight.w700,
                                letterSpacing: -.5,
                              ),
                            ),
                            const SizedBox(height: 4),
                            Text(
                              'Share a one-time code to give someone access.',
                              style: theme.textTheme.bodySmall,
                            ),
                            const SizedBox(height: 14),
                            FilledButton.icon(
                              icon: const Icon(Icons.add_rounded, size: 17),
                              onPressed: _busy
                                  ? null
                                  : () => _mutate(
                                      (api, token) => api.issueInvite(token),
                                      onSuccess: _showInvite,
                                    ),
                              label: const Text('Generate invite'),
                            ),
                          ],
                        ),
                      ),
                    ),
                    _section('Members', [
                      if (data.members.isEmpty)
                        _entry('No members yet.', Icons.group_outlined),
                      for (final member in data.members)
                        _entry(
                          _memberName(member),
                          Icons.person_outline_rounded,
                          status: member.status == 'active'
                              ? 'Active'
                              : 'Revoked',
                          action: member.status == 'active'
                              ? IconButton(
                                  tooltip: 'Revoke member',
                                  onPressed: _busy
                                      ? null
                                      : () => _confirmRevocation(
                                          title: 'Revoke member access?',
                                          detail:
                                              '${_memberName(member)} will lose access to this Milo instance.',
                                          label: 'Revoke access',
                                          onConfirm: () => _mutate(
                                            (api, token) => api.revokeMember(
                                              token,
                                              member.id,
                                            ),
                                          ),
                                        ),
                                  icon: const Icon(
                                    Icons.person_remove_outlined,
                                  ),
                                )
                              : null,
                        ),
                    ]),
                    _section('Invites', [
                      if (data.invites.isEmpty)
                        _entry('No invites yet.', Icons.key_rounded),
                      for (final invite in data.invites)
                        _entry(
                          'Invite ${_shortId(invite.id)}',
                          Icons.key_rounded,
                          detail: invite.status == 'active'
                              ? 'Expires ${_date(invite.expiresAt)}'
                              : null,
                          status: switch (invite.status) {
                            'active' => 'Active',
                            'used' => 'Used',
                            'expired' => 'Expired',
                            _ => 'Revoked',
                          },
                          action: invite.status == 'active'
                              ? IconButton(
                                  tooltip: 'Revoke invite',
                                  onPressed: _busy
                                      ? null
                                      : () => _confirmRevocation(
                                          title: 'Revoke invite?',
                                          detail: 'This code will no longer let anyone join Milo.',
                                          label: 'Revoke invite',
                                          onConfirm: () => _mutate(
                                            (api, token) => api.revokeInvite(
                                              token,
                                              invite.id,
                                            ),
                                          ),
                                        ),
                                  icon: const Icon(Icons.link_off_rounded),
                                )
                              : null,
                        ),
                    ]),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _AccessIcon extends StatelessWidget {
  const _AccessIcon({
    required this.icon,
    required this.size,
    this.accent = false,
    this.destructive = false,
  });

  final IconData icon;
  final double size;
  final bool accent;
  final bool destructive;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final tint = destructive ? colors.error : colors.primary;
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        decoration: BoxDecoration(
          color: accent
              ? tint.withValues(alpha: .13)
              : colors.surfaceContainerHigh,
          shape: BoxShape.circle,
        ),
        child: Icon(
          icon,
          color: accent ? tint : colors.onSurfaceVariant,
          size: size * .48,
        ),
      ),
    );
  }
}

class _AccessDialog extends StatelessWidget {
  const _AccessDialog({
    required this.icon,
    required this.title,
    required this.content,
    required this.actions,
    this.destructive = false,
  });

  final IconData icon;
  final String title;
  final Widget content;
  final List<Widget> actions;
  final bool destructive;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return AlertDialog(
      scrollable: true,
      icon: _AccessIcon(
        icon: icon,
        size: 48,
        accent: true,
        destructive: destructive,
      ),
      title: Text(
        title,
        textAlign: TextAlign.center,
        style: theme.textTheme.headlineSmall?.copyWith(
          fontWeight: FontWeight.w700,
          letterSpacing: -.45,
        ),
      ),
      content: content,
      actionsAlignment: MainAxisAlignment.center,
      actionsOverflowAlignment: OverflowBarAlignment.center,
      actions: actions,
    );
  }
}
