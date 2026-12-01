import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/shell/milo_bottom_nav.dart';
import '../../../app/shell/milo_top_bar.dart';
import '../../instance/data/instance_api.dart';
import '../data/conversation_repository.dart';

class ConversationHistoryScreen extends ConsumerStatefulWidget {
  const ConversationHistoryScreen({super.key, required this.session});

  final Object session;

  @override
  ConsumerState<ConversationHistoryScreen> createState() =>
      _ConversationHistoryScreenState();
}

class _ConversationHistoryScreenState
    extends ConsumerState<ConversationHistoryScreen> {
  CancelToken? _mutation;
  String? _createId;
  String? _notice;

  @override
  void dispose() {
    _mutation?.cancel();
    super.dispose();
  }

  Future<void> _newThread() async {
    if (_mutation != null) return;
    final id = _createId ??= newConversationId();
    final cancel = CancelToken();
    setState(() {
      _mutation = cancel;
      _notice = null;
    });
    try {
      await ref
          .read(conversationRepositoryProvider)
          .create(widget.session, id, cancel);
      if (!mounted) return;
      _createId = null;
      _open(id);
    } on Exception {
      if (mounted) {
        setState(() => _notice = 'Could not create a conversation. Try again.');
      }
    } finally {
      if (mounted) setState(() => _mutation = null);
    }
  }

  Future<void> _open(String id) async {
    await context.pushNamed(
      'conversation-thread',
      pathParameters: {'thread': id},
    );
    if (mounted) ref.invalidate(conversationHistoryProvider(widget.session));
  }

  Future<void> _delete(String id) async {
    if (_mutation != null) return;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Delete conversation?'),
        content: const Text(
          'This deletes the saved thread on your Milo instance. '
          'Content already sent to a provider follows that provider’s retention settings.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Delete'),
          ),
        ],
      ),
    );
    if (!mounted || confirmed != true || _mutation != null) return;
    final cancel = CancelToken();
    setState(() {
      _mutation = cancel;
      _notice = null;
    });
    try {
      await ref
          .read(conversationRepositoryProvider)
          .delete(widget.session, id, cancel);
      if (mounted) ref.invalidate(conversationHistoryProvider(widget.session));
    } on Exception {
      if (mounted) {
        setState(
          () => _notice = 'Could not delete the conversation. Try again.',
        );
      }
    } finally {
      if (mounted) setState(() => _mutation = null);
    }
  }

  @override
  Widget build(BuildContext context) {
    final history = conversationHistoryProvider(widget.session);
    final threads = ref.watch(history);
    final modelProvider = conversationModelProvider(widget.session);
    final model = ref.watch(modelProvider);
    return Scaffold(
      extendBody: true,
      appBar: const MiloTopBar(),
      bottomNavigationBar: const MiloBottomNav(currentIndex: 1),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: ListView(
              padding: const EdgeInsets.fromLTRB(20, 20, 20, 24),
              children: [
                Text(
                  'Conversations',
                  textAlign: TextAlign.center,
                  style: Theme.of(context).textTheme.headlineMedium,
                ),
                const SizedBox(height: 16),
                Center(
                  child: FilledButton.icon(
                    onPressed:
                        _mutation == null &&
                            model.valueOrNull != null &&
                            model.valueOrNull != ConversationProvider.disabled
                        ? _newThread
                        : null,
                    icon: const Icon(Icons.add),
                    label: const Text('New conversation'),
                  ),
                ),
                const SizedBox(height: 16),
                if (model.valueOrNull == ConversationProvider.disabled)
                  const Text(
                    'Conversation model is disabled on this instance. You can still read saved conversations.',
                  ),
                if (model.hasError)
                  TextButton(
                    onPressed: () => ref.invalidate(modelProvider),
                    child: const Text('Check model availability'),
                  ),
                if (_mutation != null)
                  const LinearProgressIndicator(
                    semanticsLabel: 'Updating conversations',
                  ),
                if (_notice case final notice?)
                  Semantics(liveRegion: true, child: Text(notice)),
                const SizedBox(height: 20),
                Text(
                  'Saved conversations',
                  style: Theme.of(context).textTheme.titleLarge,
                ),
                const SizedBox(height: 10),
                ...threads.when(
                  skipLoadingOnRefresh: false,
                  loading: () => [
                    const Center(
                      child: CircularProgressIndicator(
                        semanticsLabel: 'Loading conversations',
                      ),
                    ),
                  ],
                  error: (_, _) => [
                    const Text('Could not load your saved conversations.'),
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton(
                        onPressed: () => ref.invalidate(history),
                        child: const Text('Try again'),
                      ),
                    ),
                  ],
                  data: (items) => [
                    if (items.isEmpty)
                      const Text('No saved conversations yet.'),
                    for (final item in items) _threadTile(context, item),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _threadTile(BuildContext context, ConversationThread item) {
    final date = item.updatedAt.toLocal();
    final local = MaterialLocalizations.of(context);
    final stamp =
        '${local.formatFullDate(date)}, '
        '${local.formatTimeOfDay(TimeOfDay.fromDateTime(date))}';
    return Card(
      margin: const EdgeInsets.only(bottom: 8),
      clipBehavior: Clip.antiAlias,
      child: ListTile(
        leading: const Icon(Icons.chat_bubble_outline_rounded),
        title: Text(stamp),
        subtitle: Text('${item.turns} ${item.turns == 1 ? 'turn' : 'turns'}'),
        onTap: _mutation == null ? () => _open(item.id) : null,
        trailing: IconButton(
          tooltip: 'Delete conversation from $stamp',
          onPressed: _mutation == null ? () => _delete(item.id) : null,
          icon: const Icon(Icons.delete_outline),
        ),
      ),
    );
  }
}
