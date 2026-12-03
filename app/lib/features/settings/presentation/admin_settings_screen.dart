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
    builder: (dialogContext) => AlertDialog(
      scrollable: true,
      title: const Text('Invite code'),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Expires ${_date(invite.expiresAt)}. The code is shown here once.',
          ),
          const SizedBox(height: 12),
          SelectableText(invite.code),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(dialogContext).pop(),
          child: const Text('Done'),
        ),
        FilledButton(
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
          child: const Text('Copy invite code'),
        ),
      ],
    ),
  );

  Future<void> _confirmRevocation(AdminMember member) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        scrollable: true,
        title: const Text('Revoke member access?'),
        content: Text(
          '${_memberName(member)} will lose access to this Milo instance.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: const Text('Revoke access'),
          ),
        ],
      ),
    );
    if (confirmed == true && mounted) {
      await _mutate((api, token) => api.revokeMember(token, member.id));
    }
  }

  String _date(DateTime value) {
    final local = value.toLocal();
    final strings = MaterialLocalizations.of(context);
    return '${strings.formatMediumDate(local)} · ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
  }

  String _memberName(AdminMember member) =>
      member.name.isEmpty ? 'Member ${_shortId(member.id)}' : member.name;

  String _shortId(String id) => id.length > 8 ? id.substring(0, 8) : id;

  Widget _section(String title) => Padding(
    padding: const EdgeInsets.only(top: 16, bottom: 8),
    child: Semantics(
      header: true,
      child: Text(title, style: Theme.of(context).textTheme.titleLarge),
    ),
  );

  Widget _entry(String title, String detail, {Widget? action}) => Card(
    margin: const EdgeInsets.only(bottom: 8),
    child: Padding(
      padding: const EdgeInsets.fromLTRB(14, 10, 8, 10),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: Theme.of(context).textTheme.titleSmall),
                const SizedBox(height: 2),
                Text(
                  detail,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          if (action != null) ...[const SizedBox(width: 4), action],
        ],
      ),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final settings = ref.watch(_settingsProvider);
    return Scaffold(
      appBar: AppBar(
        title: const Text('Settings'),
        actions: [
          IconButton(
            tooltip: 'Refresh settings',
            onPressed: _busy
                ? null
                : () {
                    setState(() => _error = null);
                    ref.invalidate(_settingsProvider);
                  },
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 560),
            child: ListView(
              padding: const EdgeInsets.fromLTRB(20, 8, 20, 24),
              children: [
                if (_error case final message?)
                  Semantics(liveRegion: true, child: Text(message)),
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
                    _section('Invites'),
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: FilledButton.tonalIcon(
                        icon: const Icon(Icons.person_add_alt_1_outlined),
                        onPressed: _busy
                            ? null
                            : () => _mutate(
                                (api, token) => api.issueInvite(token),
                                onSuccess: _showInvite,
                              ),
                        label: const Text('Generate invite'),
                      ),
                    ),
                    const SizedBox(height: 8),
                    if (data.invites.isEmpty) const Text('No invites yet.'),
                    for (final invite in data.invites)
                      _entry(
                        'Invite ${_shortId(invite.id)}',
                        switch (invite.status) {
                          'active' =>
                            'Active · Expires ${_date(invite.expiresAt)}',
                          'used' => 'Used',
                          'expired' => 'Expired',
                          _ => 'Revoked',
                        },
                        action: invite.status == 'active'
                            ? TextButton(
                                onPressed: _busy
                                    ? null
                                    : () => _mutate(
                                        (api, token) =>
                                            api.revokeInvite(token, invite.id),
                                      ),
                                child: const Text('Revoke invite'),
                              )
                            : null,
                      ),
                    _section('Members'),
                    if (data.members.isEmpty) const Text('No members yet.'),
                    for (final member in data.members)
                      _entry(
                        _memberName(member),
                        member.status == 'active' ? 'Active' : 'Revoked',
                        action: member.status == 'active'
                            ? TextButton(
                                onPressed: _busy
                                    ? null
                                    : () => _confirmRevocation(member),
                                child: const Text('Revoke member'),
                              )
                            : null,
                      ),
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
