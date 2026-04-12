import 'package:flutter/material.dart';

import '../../../../app/theme/colors.dart';
import '../../data/discover_models.dart';
import 'discover_card_tile.dart';

class DiscoverSectionRail extends StatelessWidget {
  const DiscoverSectionRail({
    super.key,
    required this.section,
    required this.onCardTap,
  });

  final DiscoverSection section;
  final ValueChanged<DiscoverCard> onCardTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 0, 0, 32),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(right: 20),
            child: Text(
              section.title,
              style: const TextStyle(
                fontFamily: 'Manrope',
                fontSize: 18,
                fontWeight: FontWeight.w700,
                letterSpacing: 1.0,
                color: MiloColors.onSurface,
              ),
            ),
          ),
          const SizedBox(height: 12),
          SizedBox(
            height: 268,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.only(right: 20),
              itemCount: section.cards.length,
              separatorBuilder: (_, _) => const SizedBox(width: 12),
              itemBuilder: (context, index) {
                final card = section.cards[index];
                return DiscoverCardTile(
                  card: card,
                  onTap: () => onCardTap(card),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
