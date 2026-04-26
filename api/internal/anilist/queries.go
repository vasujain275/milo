package anilist

const mediaByIDQuery = `
query ($id: Int!) {
  Media(id: $id, type: ANIME) {
    id
    idMal
    title {
      romaji
      english
      native
    }
    description
    coverImage {
      large
      extraLarge
      medium
    }
    bannerImage
    genres
    episodes
    duration
    status
    isAdult
    season
    seasonYear
    studios {
      nodes {
        name
        isAnimationStudio
      }
    }
    averageScore
    popularity
    nextAiringEpisode {
      airingAt
      timeUntilAiring
      episode
    }
    startDate {
      year
      month
      day
    }
    endDate {
      year
      month
      day
    }
    format
    source
  }
}
`

const searchAnimeQuery = `
query ($search: String!, $page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    media(search: $search, type: ANIME, sort: POPULARITY_DESC) {
      id
      idMal
      title {
        romaji
        english
        native
      }
      description
      coverImage {
        large
        extraLarge
      }
      bannerImage
      genres
      episodes
      status
      isAdult
      season
      seasonYear
      averageScore
      popularity
      nextAiringEpisode {
        airingAt
        episode
      }
    }
  }
}
`

const popularAnimeQuery = `
query ($page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    media(type: ANIME, sort: POPULARITY_DESC, status_in: [RELEASING, FINISHED]) {
      id
      idMal
      title {
        romaji
        english
        native
      }
      description
      coverImage {
        large
        extraLarge
      }
      bannerImage
      genres
      episodes
      status
      isAdult
      season
      seasonYear
      averageScore
      popularity
      nextAiringEpisode {
        airingAt
        episode
      }
    }
  }
}
`

const seasonalAnimeQuery = `
query ($season: MediaSeason!, $seasonYear: Int!, $page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    media(type: ANIME, season: $season, seasonYear: $seasonYear, sort: POPULARITY_DESC) {
      id
      idMal
      title {
        romaji
        english
        native
      }
      description
      coverImage {
        large
        extraLarge
      }
      bannerImage
      genres
      episodes
      status
      isAdult
      season
      seasonYear
      averageScore
      popularity
      nextAiringEpisode {
        airingAt
        episode
      }
    }
  }
}
`

const trendingAnimeQuery = `
query ($page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    media(type: ANIME, sort: TRENDING_DESC) {
      id
      idMal
      title {
        romaji
        english
        native
      }
      description
      coverImage {
        large
        extraLarge
      }
      bannerImage
      genres
      episodes
      status
      isAdult
      season
      seasonYear
      averageScore
      popularity
      nextAiringEpisode {
        airingAt
        episode
      }
    }
  }
}
`
