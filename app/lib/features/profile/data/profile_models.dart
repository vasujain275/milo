class ProfileResponse {
  final ProfileUser user;
  final ProfileTasteMemory tasteMemory;
  final ProfileMemoryData memory;
  final Map<String, ProfileConnection> providers;

  const ProfileResponse({
    required this.user,
    required this.tasteMemory,
    required this.memory,
    required this.providers,
  });

  factory ProfileResponse.fromJson(Map<String, dynamic> json) {
    return ProfileResponse(
      user: ProfileUser.fromJson(
        (json['user'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      tasteMemory: ProfileTasteMemory.fromJson(
        (json['taste_memory'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      memory: ProfileMemoryData.fromJson(
        (json['memory'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      providers: _parseProviders(json['providers']),
    );
  }

  static Map<String, ProfileConnection> _parseProviders(dynamic rawProviders) {
    if (rawProviders is Map) {
      return rawProviders.map(
        (key, value) => MapEntry(
          key.toString(),
          ProfileConnection.fromJson({
            'provider': key.toString(),
            ...(value as Map?)?.cast<String, dynamic>() ?? const {},
          }),
        ),
      );
    }

    if (rawProviders is List) {
      return {
        for (final item in rawProviders)
          if (item is Map)
            (item['provider'] as String? ?? ''): ProfileConnection.fromJson(
              item.cast<String, dynamic>(),
            ),
      }..removeWhere((key, value) => key.isEmpty);
    }

    return const {};
  }
}

class ProfileUser {
  final String name;
  final String? email;
  final String? avatarUrl;

  const ProfileUser({required this.name, this.email, this.avatarUrl});

  factory ProfileUser.fromJson(Map<String, dynamic> json) {
    return ProfileUser(
      name: (json['name'] as String?) ?? 'Signed in',
      email: json['email'] as String?,
      avatarUrl:
          json['avatar_url'] as String? ?? json['picture_url'] as String?,
    );
  }
}

class ProfileTasteMemory {
  final List<ProfileTasteCategory> categories;

  const ProfileTasteMemory({required this.categories});

  factory ProfileTasteMemory.fromJson(Map<String, dynamic> json) {
    final rawCategories = json['categories'];
    final categories = <ProfileTasteCategory>[];

    if (rawCategories is Map) {
      for (final entry in rawCategories.entries) {
        final value = entry.value;
        if (value is List && value.isNotEmpty) {
          categories.add(
            ProfileTasteCategory.fromJson({'label': entry.key, 'items': value}),
          );
        }
      }
    } else if (rawCategories is List) {
      for (final item in rawCategories) {
        categories.add(
          ProfileTasteCategory.fromJson((item as Map).cast<String, dynamic>()),
        );
      }
    }

    return ProfileTasteMemory(categories: categories);
  }
}

class ProfileMemoryData {
  final List<String> summaries;
  final List<ProfileMemoryFact> facts;

  const ProfileMemoryData({required this.summaries, required this.facts});

  factory ProfileMemoryData.fromJson(Map<String, dynamic> json) {
    final summaries =
        (json['summaries'] as List?)?.map((e) => e.toString()).toList() ??
        const [];

    final factsRaw = json['facts'];
    final facts = <ProfileMemoryFact>[];

    if (factsRaw is List) {
      for (final item in factsRaw) {
        if (item is Map) {
          facts.add(ProfileMemoryFact.fromJson(item.cast<String, dynamic>()));
        }
      }
    }

    return ProfileMemoryData(summaries: summaries, facts: facts);
  }
}

class ProfileMemoryFact {
  final String id;
  final String content;
  final String sensitivity;
  final String? category;

  const ProfileMemoryFact({
    required this.id,
    required this.content,
    required this.sensitivity,
    this.category,
  });

  factory ProfileMemoryFact.fromJson(Map<String, dynamic> json) {
    return ProfileMemoryFact(
      id: json['id']?.toString() ?? '',
      content: json['content']?.toString() ?? '',
      sensitivity: json['sensitivity']?.toString() ?? 'normal',
      category: json['category']?.toString(),
    );
  }
}

class ProfileTasteCategory {
  final String label;
  final List<String> items;

  const ProfileTasteCategory({required this.label, required this.items});

  factory ProfileTasteCategory.fromJson(Map<String, dynamic> json) {
    final items = (json['items'] as List? ?? const []).map((e) {
      if (e is Map) {
        final map = e.cast<String, dynamic>();
        final value = map['value'];
        if (value != null) return value.toString();
      }
      return e.toString();
    }).toList();
    return ProfileTasteCategory(
      label:
          (json['label'] as String?) ??
          (json['category'] as String?) ??
          'Taste',
      items: items,
    );
  }
}

class ProfileConnection {
  final String provider;
  final String? username;
  final bool connected;

  const ProfileConnection({
    required this.provider,
    this.username,
    required this.connected,
  });

  factory ProfileConnection.fromJson(Map<String, dynamic> json) {
    return ProfileConnection(
      provider: (json['provider'] as String?) ?? '',
      username: json['username'] as String?,
      connected:
          json['connected'] as bool? ?? json['is_connected'] as bool? ?? true,
    );
  }
}
