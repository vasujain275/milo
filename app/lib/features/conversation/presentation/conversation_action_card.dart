import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../catalog/data/watchlist_operations.dart';
import '../../catalog/presentation/cinematic_artwork.dart';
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
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                CinematicArtwork(
                  height: 150,
                  compact: true,
                  title: proposal.target.title,
                  icon: proposal.action == ProposalAction.watchlist
                      ? Icons.bookmark_outline_rounded
                      : Icons.play_circle_outline_rounded,
                ),
                const SizedBox(height: 14),
                Text(
                  proposalInstruction(proposal),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.labelLarge?.copyWith(
                    color: theme.colorScheme.primary,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  proposalIdentity(proposal),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                if (proposal.target.episodeTitle case final title?) ...[
                  const SizedBox(height: 4),
                  Text(title, textAlign: TextAlign.center),
                ],
                const SizedBox(height: 10),
                Center(
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 13,
                      vertical: 7,
                    ),
                    decoration: BoxDecoration(
                      color: theme.colorScheme.surfaceContainerHigh,
                      borderRadius: BorderRadius.circular(30),
                    ),
                    child: Text(
                      proposalChange(proposal),
                      textAlign: TextAlign.center,
                      style: theme.textTheme.labelLarge,
                    ),
                  ),
                ),
                if (proposal.action == ProposalAction.watchlist)
                  if (proposal.currentStatus case final current?) ...[
                    const SizedBox(height: 5),
                    Text(
                      'Current · ${watchlistStatusLabel(current)}',
                      textAlign: TextAlign.center,
                      style: theme.textTheme.bodySmall,
                    ),
                  ],
                const SizedBox(height: 12),
                Semantics(
                  liveRegion: true,
                  child: Text(status, textAlign: TextAlign.center),
                ),
                if (working)
                  const Padding(
                    padding: EdgeInsets.only(top: 8),
                    child: LinearProgressIndicator(
                      semanticsLabel: 'Checking action',
                    ),
                  ),
                if (controls.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  Wrap(
                    alignment: WrapAlignment.center,
                    spacing: 8,
                    runSpacing: 4,
                    children: controls,
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}
