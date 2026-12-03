import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../catalog/data/watchlist_operations.dart';
import '../../next_up/data/next_up_repository.dart';
import '../data/conversation_proposal.dart';

String proposalInstruction(ConversationProposal proposal) =>
    switch (proposal.action) {
      ProposalAction.watchlist => 'Update Watchlist',
      ProposalAction.episodeWatched => 'Mark episode watched',
    };

String proposalIdentity(
  ConversationProposal proposal, {
  bool includeId = true,
}) {
  final target = proposal.target;
  return catalogTitleIdentity((
    key: (type: target.type, id: target.id),
    title: target.title,
    year: target.year,
    status: proposal.currentStatus,
    poster: null,
  ), includeId: includeId);
}

String proposalChange(ConversationProposal proposal) {
  final target = proposal.target;
  return switch (proposal.action) {
    ProposalAction.watchlist =>
      'Set to ${watchlistStatusLabel(target.status!.name)}',
    ProposalAction.episodeWatched
        when target.numbering == EpisodeNumbering.season =>
      'Season ${target.season}, Episode ${target.number}',
    ProposalAction.episodeWatched =>
      'Episode ${target.number} (absolute numbering)',
  };
}

String proposalReadback(
  ConversationProposal proposal, {
  required bool spokenConfirmation,
}) => [
  proposalInstruction(proposal),
  proposal.target.title,
  proposalIdentity(proposal, includeId: false),
  ?proposal.target.episodeTitle,
  proposalChange(proposal),
  if (spokenConfirmation)
    'To confirm this change, say yes in a new recording, or tap Confirm'
  else
    'To confirm this change, tap Confirm',
].join('. ');

class ConversationActionCard extends StatelessWidget {
  const ConversationActionCard({
    super.key,
    required this.proposal,
    required this.status,
    required this.controls,
    this.working = false,
  });

  final ConversationProposal proposal;
  final String status;
  final List<Widget> controls;
  final bool working;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final target = proposal.target;
    final change = proposalChange(proposal);
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        constraints: const BoxConstraints(maxWidth: 460),
        margin: const EdgeInsets.symmetric(vertical: 10),
        padding: const EdgeInsets.fromLTRB(14, 13, 14, 8),
        decoration: BoxDecoration(
          color: theme.colorScheme.surfaceContainerLow,
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: theme.colorScheme.outlineVariant),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Container(
                  width: 40,
                  height: 40,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: theme.colorScheme.surfaceContainerHigh,
                    shape: BoxShape.circle,
                  ),
                  child: Icon(
                    proposal.action == ProposalAction.watchlist
                        ? Icons.bookmark_outline_rounded
                        : Icons.play_circle_outline_rounded,
                    size: 22,
                    color: theme.colorScheme.primary,
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        proposalInstruction(proposal),
                        style: theme.textTheme.labelMedium,
                      ),
                      const SizedBox(height: 3),
                      Text(
                        target.title,
                        style: theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w700,
                          height: 1.18,
                        ),
                      ),
                      Text(
                        proposalIdentity(proposal),
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            if (target.episodeTitle case final title?)
              Text(title, style: theme.textTheme.titleSmall),
            Text(
              change,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.primary,
                fontWeight: FontWeight.w600,
              ),
            ),
            if (proposal.action == ProposalAction.watchlist)
              if (proposal.currentStatus case final current?)
                Text(
                  'Current · ${watchlistStatusLabel(current)}',
                  style: theme.textTheme.bodySmall,
                ),
            const SizedBox(height: 8),
            AnimatedSwitcher(
              duration: MediaQuery.disableAnimationsOf(context)
                  ? Duration.zero
                  : const Duration(milliseconds: 220),
              child: Semantics(
                key: ValueKey(status),
                liveRegion: true,
                child: Text(
                  status,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            ),
            if (working)
              const Padding(
                padding: EdgeInsets.only(top: 8),
                child: LinearProgressIndicator(
                  semanticsLabel: 'Checking action',
                ),
              ),
            if (controls.isNotEmpty) ...[
              const SizedBox(height: 6),
              Wrap(spacing: 8, runSpacing: 4, children: controls),
            ],
          ],
        ),
      ),
    );
  }
}
