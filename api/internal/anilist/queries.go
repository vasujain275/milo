package anilist

const mediaCompactSelection = `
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
    tags {
      name
      description
      rank
      isMediaSpoiler
      category
    }
    episodes
    duration
    status
    isAdult
    season
    seasonYear
    format
    source
    siteUrl
    averageScore
    meanScore
    popularity
    favourites
    nextAiringEpisode {
      airingAt
      timeUntilAiring
      episode
    }
`

const mediaDetailSelection = `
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
    tags {
      name
      description
      rank
      isMediaSpoiler
      category
    }
    episodes
    duration
    status
    isAdult
    season
    seasonYear
    format
    source
    siteUrl
    averageScore
    meanScore
    popularity
    favourites
    rankings {
      rank
      type
      allTime
    }
    trailer {
      id
      site
      thumbnail
    }
    externalLinks {
      id
      url
      site
      type
      language
      color
    }
    streamingEpisodes {
      title
      thumbnail
      url
      site
    }
    relations {
      nodes {
        ` + mediaCompactSelection + `
      }
    }
    recommendations {
      nodes {
        rating
        media {
          ` + mediaCompactSelection + `
        }
      }
    }
    characters {
      nodes {
        id
        name {
          first
          middle
          last
          full
          native
          userPreferred
        }
        image {
          large
          medium
        }
        description
        gender
        age
        dateOfBirth {
          year
          month
          day
        }
        bloodType
        favourites
        siteUrl
      }
    }
    staff {
      nodes {
        id
        name {
          first
          middle
          last
          full
          native
          userPreferred
        }
        image {
          large
          medium
        }
        description
        gender
        dateOfBirth {
          year
          month
          day
        }
        dateOfDeath {
          year
          month
          day
        }
        age
        homeTown
        languageV2
        primaryOccupations
        yearsActive
        favourites
        siteUrl
      }
    }
    studios {
      nodes {
        id
        name
        isAnimationStudio
        favourites
        siteUrl
      }
    }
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
`

const searchMediaQuery = `
query ($type: MediaType!, $query: String, $page: Int, $perPage: Int, $format: MediaFormat, $status: MediaStatus, $season: MediaSeason, $seasonYear: Int, $genres: [String], $excludedGenres: [String], $tags: [String], $sort: [MediaSort]) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    media(search: $query, type: $type, format: $format, status: $status, season: $season, seasonYear: $seasonYear, genre_in: $genres, genre_not_in: $excludedGenres, tag_in: $tags, sort: $sort) {
      ` + mediaCompactSelection + `
    }
  }
}
`

const mediaDetailQuery = `
query ($type: MediaType!, $id: Int, $idMal: Int) {
  Media(id: $id, idMal: $idMal, type: $type) {
    ` + mediaDetailSelection + `
  }
}
`

const browseMediaQuery = `
query ($type: MediaType!, $page: Int, $perPage: Int, $format: MediaFormat, $status: MediaStatus, $season: MediaSeason, $seasonYear: Int, $genres: [String], $excludedGenres: [String], $tags: [String], $sort: [MediaSort]) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    media(type: $type, format: $format, status: $status, season: $season, seasonYear: $seasonYear, genre_in: $genres, genre_not_in: $excludedGenres, tag_in: $tags, sort: $sort) {
      ` + mediaCompactSelection + `
    }
  }
}
`

const searchCharactersQuery = `
query ($query: String, $page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    characters(search: $query, sort: SEARCH_MATCH) {
      id
      name {
        first
        middle
        last
        full
        native
        userPreferred
      }
      image {
        large
        medium
      }
      description
      gender
      age
      dateOfBirth {
        year
        month
        day
      }
      bloodType
      favourites
      siteUrl
    }
  }
}
`

const characterDetailQuery = `
query ($id: Int!) {
  Character(id: $id) {
    id
    name {
      first
      middle
      last
      full
      native
      userPreferred
    }
    image {
      large
      medium
    }
    description
    gender
    age
    dateOfBirth {
      year
      month
      day
    }
    bloodType
    favourites
    siteUrl
    media {
      nodes {
        ` + mediaCompactSelection + `
      }
    }
  }
}
`

const searchStaffQuery = `
query ($query: String, $page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    staff(search: $query, sort: SEARCH_MATCH) {
      id
      name {
        first
        middle
        last
        full
        native
        userPreferred
      }
      image {
        large
        medium
      }
      description
      gender
      dateOfBirth {
        year
        month
        day
      }
      dateOfDeath {
        year
        month
        day
      }
      age
      homeTown
      languageV2
      primaryOccupations
      yearsActive
      favourites
      siteUrl
    }
  }
}
`

const staffDetailQuery = `
query ($id: Int!) {
  Staff(id: $id) {
    id
    name {
      first
      middle
      last
      full
      native
      userPreferred
    }
    image {
      large
      medium
    }
    description
    gender
    dateOfBirth {
      year
      month
      day
    }
    dateOfDeath {
      year
      month
      day
    }
    age
    homeTown
    languageV2
    primaryOccupations
    yearsActive
    favourites
    siteUrl
    staffMedia {
      nodes {
        ` + mediaCompactSelection + `
      }
    }
  }
}
`

const searchStudiosQuery = `
query ($query: String, $page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    studios(search: $query, sort: SEARCH_MATCH) {
      id
      name
      isAnimationStudio
      favourites
      siteUrl
    }
  }
}
`

const studioDetailQuery = `
query ($id: Int!) {
  Studio(id: $id) {
    id
    name
    isAnimationStudio
    favourites
    siteUrl
    media {
      nodes {
        ` + mediaCompactSelection + `
      }
    }
  }
}
`

const publicUserListQuery = `
query ($username: String, $userId: Int, $type: MediaType!, $status: MediaListStatus, $page: Int, $perPage: Int) {
  Page(page: $page, perPage: $perPage) {
    pageInfo {
      total
      currentPage
      lastPage
      hasNextPage
      perPage
    }
    mediaList(userName: $username, userId: $userId, type: $type, status: $status, sort: UPDATED_TIME_DESC) {
      id
      status
      score
      progress
      updatedAt
      media {
        ` + mediaCompactSelection + `
      }
    }
  }
}
`
