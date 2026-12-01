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
    return Align(
      alignment: Alignment.centerLeft,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 580),
        child: Card(
          color: theme.colorScheme.surfaceContainerLow,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(24),
            side: BorderSide(color: theme.colorScheme.outlineVariant),
          ),
          margin: const EdgeInsets.symmetric(vertical: 10),
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(
                      proposal.action == ProposalAction.watchlist
                          ? Icons.bookmark_outline
                          : Icons.play_circle_outline,
                      color: theme.colorScheme.primary,
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        proposalInstruction(proposal),
                        style: theme.textTheme.titleMedium,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                Text(proposal.target.title, style: theme.textTheme.titleLarge),
                Text(proposalIdentity(proposal)),
                if (proposal.target.episodeTitle case final title?) Text(title),
                Text(
                  proposalChange(proposal),
                  style: theme.textTheme.titleSmall?.copyWith(
                    color: theme.colorScheme.primary,
                  ),
                ),
                if (proposal.action == ProposalAction.watchlist)
                  if (proposal.currentStatus case final current?)
                    Text('Current status: ${watchlistStatusLabel(current)}'),
                const SizedBox(height: 8),
                Semantics(liveRegion: true, child: Text(status)),
                if (working)
                  const LinearProgressIndicator(
                    semanticsLabel: 'Checking action',
                  ),
                if (controls.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Wrap(spacing: 8, runSpacing: 4, children: controls),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}
