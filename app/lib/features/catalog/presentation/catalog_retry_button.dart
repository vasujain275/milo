import 'dart:async';

import 'package:material_ui/material_ui.dart';

class CatalogRetryButton extends StatefulWidget {
  const CatalogRetryButton({
    super.key,
    required this.label,
    required this.onPressed,
    this.retryAt,
  });

  final String label;
  final VoidCallback onPressed;
  final DateTime? retryAt;

  @override
  State<CatalogRetryButton> createState() => _CatalogRetryButtonState();
}

class _CatalogRetryButtonState extends State<CatalogRetryButton> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _schedule();
  }

  @override
  void didUpdateWidget(CatalogRetryButton oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.retryAt != oldWidget.retryAt) _schedule();
  }

  void _schedule() {
    _timer?.cancel();
    final delay = widget.retryAt?.difference(DateTime.now());
    if (delay != null && delay > Duration.zero) {
      _timer = Timer(delay, () => setState(() => _timer = null));
    } else {
      _timer = null;
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => OutlinedButton(
    onPressed: _timer == null ? widget.onPressed : null,
    child: Text(widget.label),
  );
}
