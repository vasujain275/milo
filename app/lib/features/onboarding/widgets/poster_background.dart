import 'package:flutter/material.dart';
import 'package:cached_network_image/cached_network_image.dart';
import '../../../app/theme/colors.dart';

/// Hardcoded curated posters from TMDB for the start screen background.
/// Mix of top-rated movies, TV series, and anime for cinematic variety.
const List<String> _curatedPosters = [
  // Top-Rated Movies
  'https://image.tmdb.org/t/p/w342/9cqNxx0GxF0bflZmeSMuL5tnGzr.jpg', // The Shawshank Redemption
  'https://image.tmdb.org/t/p/w342/3bhkrj58Vtu7enYsRolD1fZdja1.jpg', // The Godfather
  'https://image.tmdb.org/t/p/w342/sF1U4EUQS8YHUYjNl3pMGNIQyr0.jpg', // Schindler's List
  'https://image.tmdb.org/t/p/w342/qJ2tW6WMUDux911r6m7haRef0WH.jpg', // The Dark Knight
  'https://image.tmdb.org/t/p/w342/39wmItIWsg5sZMyRUHLkWBcuVCM.jpg', // Spirited Away
  'https://image.tmdb.org/t/p/w342/8VG8fDNiy50H4FedGwdSVUPoaJe.jpg', // The Green Mile
  'https://image.tmdb.org/t/p/w342/rCzpDGLbOoPwLjy3OAm5NUPOTrC.jpg', // LOTR: Return of the King
  'https://image.tmdb.org/t/p/w342/7IiTTgloJzvGI1TAYymCfbfl3vT.jpg', // Parasite
  'https://image.tmdb.org/t/p/w342/vQWk5YBFWF4bZaofAbv0tShwBvQ.jpg', // Pulp Fiction
  'https://image.tmdb.org/t/p/w342/q719jXXEzOoYaps6babgKnONONX.jpg', // Your Name
  'https://image.tmdb.org/t/p/w342/yQvGrMoipbRoddT0ZR8tPoR7NfX.jpg', // Interstellar
  'https://image.tmdb.org/t/p/w342/saHP97rTPS5eLmrLQEcANmKrsFl.jpg', // Forrest Gump
  // Top-Rated TV Series
  'https://image.tmdb.org/t/p/w342/ztkUQFLlC19CCMYHW9o1zWhJRNq.jpg', // Breaking Bad
  'https://image.tmdb.org/t/p/w342/fqldf2t8ztc9aiwn3k6mlX3tvRT.jpg', // Arcane
  'https://image.tmdb.org/t/p/w342/9RQhVb3r3mCMqYVhLoCu4EvuipP.jpg', // Avatar: The Last Airbender
  'https://image.tmdb.org/t/p/w342/hlLXt2tOPT6RRnjiUmoxyG1LTFi.jpg', // Chernobyl
  'https://image.tmdb.org/t/p/w342/zjg4jpK1Wp2kiRvtt5ND0kznako.jpg', // Better Call Saul
  'https://image.tmdb.org/t/p/w342/WGRQ8FpjkDTzivQJ43t94bOuY0.jpg', // Rick and Morty
  // Japanese Anime
  'https://image.tmdb.org/t/p/w342/dqZENchTd7lp5zht7BdlqM7RBhD.jpg', // Frieren: Beyond Journey's End
  'https://image.tmdb.org/t/p/w342/uiIB9ctqZFbfRXXimtpmZb5dusi.jpg', // One Piece
  'https://image.tmdb.org/t/p/w342/5ZFUEOULaVml7pQuXxhpR2SmVUw.jpg', // Fullmetal Alchemist: Brotherhood
  'https://image.tmdb.org/t/p/w342/hTP1DtLGFamjfu8WqjnuQdP1n4i.jpg', // Attack on Titan
  'https://image.tmdb.org/t/p/w342/fHpKWq9ayzSk8nSwqRuaAUemRKh.jpg', // Jujutsu Kaisen
  'https://image.tmdb.org/t/p/w342/i2EEr2uBvRlAwJ8d8zTG2Y19mIa.jpg', // Hunter x Hunter
  'https://image.tmdb.org/t/p/w342/Asv6ornwVeMxKUdA5ySLMrgENwy.jpg', // Naruto
  'https://image.tmdb.org/t/p/w342/yfyToia25GnvjY7FPAGaCm3lKRc.jpg', // Dragon Ball Z
  'https://image.tmdb.org/t/p/w342/7NAvPYPAu7MeHwP8E9sn81PqsRh.jpg', // SPY x FAMILY
  'https://image.tmdb.org/t/p/w342/ogAWwbh3frWtiTyyXrZaVFtqCgp.jpg', // JoJo's Bizarre Adventure
];

/// 3-column grid of grayscale movie posters as background
class PosterBackground extends StatelessWidget {
  const PosterBackground({super.key});

  @override
  Widget build(BuildContext context) {
    return Opacity(
      opacity: 0.3,
      child: ColorFiltered(
        colorFilter: const ColorFilter.mode(Colors.grey, BlendMode.saturation),
        child: GridView.builder(
          physics: const NeverScrollableScrollPhysics(),
          padding: EdgeInsets.zero,
          gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
            crossAxisCount: 3,
            childAspectRatio: 2 / 3, // Movie poster aspect ratio
            crossAxisSpacing: 4,
            mainAxisSpacing: 4,
          ),
          itemCount: _curatedPosters.length * 2, // Repeat for full coverage
          itemBuilder: (context, index) {
            final posterUrl = _curatedPosters[index % _curatedPosters.length];
            return CachedNetworkImage(
              imageUrl: posterUrl,
              fit: BoxFit.cover,
              placeholder: (context, url) =>
                  Container(color: MiloColors.surfaceContainerHighest),
              errorWidget: (context, url, error) =>
                  Container(color: MiloColors.surfaceContainerHigh),
            );
          },
        ),
      ),
    );
  }
}
