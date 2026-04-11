class OnboardingPoster {
  final String id;
  final String provider;
  final String contentType;
  final String title;
  final String posterUrl;

  const OnboardingPoster({
    required this.id,
    required this.provider,
    required this.contentType,
    required this.title,
    required this.posterUrl,
  });

  factory OnboardingPoster.fromJson(Map<String, dynamic> json) {
    return OnboardingPoster(
      id: json['id'] as String? ?? '',
      provider: json['provider'] as String? ?? '',
      contentType: json['content_type'] as String? ?? '',
      title: json['title'] as String? ?? '',
      posterUrl: json['poster_url'] as String? ?? '',
    );
  }
}
