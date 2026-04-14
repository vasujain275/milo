extension StringHtmlCleaner on String {
  String cleanHtml() {
    return replaceAll(RegExp(r'<[^>]*>|&lt;[^&]*&gt;'), '') // Removes <tag> and &lt;tag&gt;
        .replaceAll('&amp;', '&')
        .replaceAll('&quot;', '"')
        .replaceAll('&#39;', "'")
        .replaceAll('&lt;', '<')
        .replaceAll('&gt;', '>')
        .replaceAll('&nbsp;', ' ')
        .replaceAll(RegExp(r'\s+'), ' ') // Normalize spaces
        .trim();
  }
}
