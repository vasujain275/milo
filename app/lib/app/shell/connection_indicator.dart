import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Connection states for the top bar indicator
enum ConnectionStatus { connected, connecting, disconnected, error }

/// Provider for current connection status
final connectionStatusProvider = StateProvider<ConnectionStatus>((ref) {
  return ConnectionStatus.connected;
});

/// Status indicator dot showing backend connection state.
class ConnectionIndicator extends ConsumerWidget {
  const ConnectionIndicator({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final status = ref.watch(connectionStatusProvider);

    final color = switch (status) {
      ConnectionStatus.connected => const Color(0xFF4CAF50),
      ConnectionStatus.connecting => const Color(0xFF7C8FA3),
      ConnectionStatus.disconnected => const Color(0xFF4A4A4A),
      ConnectionStatus.error => const Color(0xFFFF6B6B),
    };

    if (status == ConnectionStatus.connecting) {
      return _PulsingDot(color: color);
    }
    return _StaticDot(color: color, label: _labelForStatus(status));
  }
}

class _StaticDot extends StatelessWidget {
  const _StaticDot({required this.color, required this.label});
  final Color color;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: label,
      child: Container(
        width: 7,
        height: 7,
        decoration: BoxDecoration(color: color, shape: BoxShape.circle),
      ),
    );
  }
}

String _labelForStatus(ConnectionStatus status) {
  return switch (status) {
    ConnectionStatus.connected => 'Connected',
    ConnectionStatus.disconnected => 'Offline',
    ConnectionStatus.error => 'Connection error',
    ConnectionStatus.connecting => 'Connecting',
  };
}

class _PulsingDot extends StatefulWidget {
  const _PulsingDot({required this.color});
  final Color color;

  @override
  State<_PulsingDot> createState() => _PulsingDotState();
}

class _PulsingDotState extends State<_PulsingDot>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final Animation<double> _opacity;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(seconds: 1),
    )..repeat(reverse: true);

    _opacity = Tween<double>(
      begin: 0.5,
      end: 1.0,
    ).animate(CurvedAnimation(parent: _controller, curve: Curves.easeInOut));
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: 'Connecting',
      child: FadeTransition(
        opacity: _opacity,
        child: Container(
          width: 7,
          height: 7,
          decoration: BoxDecoration(
            color: widget.color,
            shape: BoxShape.circle,
          ),
        ),
      ),
    );
  }
}
