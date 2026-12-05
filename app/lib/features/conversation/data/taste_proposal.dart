typedef TasteProposal = ({
  String id,
  String kind,
  String scope,
  String key,
  String value,
  String polarity,
  String? previousValue,
  DateTime expiresAt,
});

TasteProposal parseTasteProposal(Object? value) {
  if (value
      case {
        'id': final String id,
        'kind': final String kind,
        'scope': final String scope,
        'key': final String key,
        'value': final String preference,
        'polarity': final String polarity,
        'expires_at': final String expiresAt,
      }
      when _proposalId.hasMatch(id) &&
          const {'explicit', 'inferred', 'correction'}.contains(kind) &&
          scope.isNotEmpty &&
          key.isNotEmpty &&
          preference.isNotEmpty &&
          const {'like', 'avoid'}.contains(polarity)) {
    final expiry = DateTime.tryParse(expiresAt);
    final previous = value['previous_value'];
    if (expiry != null &&
        (previous == null || previous is String) &&
        (kind != 'correction' ||
            previous is String && previous.trim().isNotEmpty)) {
      return (
        id: id,
        kind: kind,
        scope: scope,
        key: key,
        value: preference,
        polarity: polarity,
        previousValue: previous as String?,
        expiresAt: expiry,
      );
    }
  }
  throw const FormatException('Invalid taste proposal');
}

final _proposalId = RegExp(
  r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$',
);
