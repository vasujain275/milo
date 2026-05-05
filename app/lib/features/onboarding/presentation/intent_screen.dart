import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:milo/app/theme/colors.dart';
import 'package:milo/features/onboarding/providers/quiz_provider.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/core/api/api_client.dart';

class IntentScreen extends ConsumerStatefulWidget {
  const IntentScreen({super.key});

  @override
  ConsumerState<IntentScreen> createState() => _IntentScreenState();
}

class _IntentScreenState extends ConsumerState<IntentScreen> {
  String? _selected;
  bool _loading = false;

  Future<void> _selectIntent(String intent) async {
    if (_loading) return;
    setState(() {
      _selected = intent;
      _loading = true;
    });
    try {
      await ref.read(setOnboardingIntentProvider)(intent);
      ref.invalidate(onboardingStatusProvider);
      final needsAniList = intent != 'western_only';
      final providerState = await ref.read(providerConnectionsProvider.future);
      final isConnected = providerState.isConnected('anilist');
      if (needsAniList && !isConnected) {
        if (mounted) context.go('/anilist-connect');
      } else {
        if (mounted) context.go('/quiz');
      }
    } on DioException catch (e) {
      if (mounted) _showError(e.userMessage);
    } catch (_) {
      if (mounted) _showError('Could not save your choice. Please try again.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _showError(String message) {
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(
          content: Text(message),
          backgroundColor: MiloColors.error,
          behavior: SnackBarBehavior.floating,
        ),
      );
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const SizedBox(height: 32),
              Text(
                'What are you looking to watch?',
                style: Theme.of(context).textTheme.headlineSmall?.copyWith(
                  color: MiloColors.onSurface,
                  fontWeight: FontWeight.w700,
                ),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 12),
              Text(
                'Pick one to personalize your onboarding.',
                style: Theme.of(context).textTheme.bodyLarge?.copyWith(
                  color: MiloColors.onSurfaceVariant,
                ),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 32),
              _IntentCard(
                label: 'Movies & TV',
                description: 'Western films, shows, and series',
                selected: _selected == 'western_only',
                loading: _loading && _selected == 'western_only',
                onTap: () => _selectIntent('western_only'),
              ),
              const SizedBox(height: 16),
              _IntentCard(
                label: 'Anime',
                description: 'Anime-first recommendations',
                selected: _selected == 'anime_only',
                loading: _loading && _selected == 'anime_only',
                onTap: () => _selectIntent('anime_only'),
              ),
              const SizedBox(height: 16),
              _IntentCard(
                label: 'A bit of both',
                description: 'Anime and western content together',
                selected: _selected == 'mixed',
                loading: _loading && _selected == 'mixed',
                onTap: () => _selectIntent('mixed'),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _IntentCard extends StatelessWidget {
  const _IntentCard({
    required this.label,
    required this.description,
    required this.selected,
    required this.loading,
    required this.onTap,
  });

  final String label;
  final String description;
  final bool selected;
  final bool loading;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: loading ? null : onTap,
      borderRadius: BorderRadius.circular(20),
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 250),
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
          color: selected
              ? MiloColors.surfaceContainerHigh
              : MiloColors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(20),
          border: Border.all(
            color: selected ? MiloColors.primary : Colors.transparent,
          ),
        ),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    label,
                    style: const TextStyle(
                      fontSize: 20,
                      fontWeight: FontWeight.w700,
                      color: MiloColors.onSurface,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    description,
                    style: const TextStyle(color: MiloColors.onSurfaceVariant),
                  ),
                ],
              ),
            ),
            if (loading)
              const SizedBox(
                width: 24,
                height: 24,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            else
              Icon(
                selected ? Icons.check_circle : Icons.arrow_forward,
                color: selected
                    ? MiloColors.primary
                    : MiloColors.onSurfaceVariant,
              ),
          ],
        ),
      ),
    );
  }
}
