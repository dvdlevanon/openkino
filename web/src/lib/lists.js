// Where each outside list comes from: links for a list shelf's "about"
// box, by the list's kind (and its decade or genre). Each link is a
// source's key (worded by the interface: shelves.src.<key>) and a URL.
// Pure, tested with `node --test`.

const wikipedia = (page) => ({ key: 'wikipedia', url: 'https://en.wikipedia.org/wiki/' + page });
const wikidata = (item) => ({ key: 'wikidata', url: 'https://www.wikidata.org/wiki/' + item });
const site = (url) => ({ key: 'official', url });
const imdb = (url) => ({ key: 'imdb', url });
const datasets = { key: 'datasets', url: 'https://developer.imdb.com/non-commercial-datasets/' };

// imdbGenre is IMDb's name for a genre id, in its search links.
const imdbGenre = { 'science-fiction': 'sci-fi' };

// imdbSearch is IMDb's own search for the same cut: feature films (or
// miniseries) by rating, with as many votes as the list asks.
const imdbSearch = (q) => imdb('https://www.imdb.com/search/title/?' + q + '&sort=user_rating,desc');

const sources = {
  top: () => [imdb('https://www.imdb.com/chart/top/'), datasets],
  series: () => [imdb('https://www.imdb.com/chart/toptv/'), datasets],
  miniseries: () => [imdbSearch('title_type=tv_miniseries&num_votes=10000,'), datasets],
  decade: ({ decade }) => [imdbSearch(`title_type=feature&release_date=${decade}-01-01,${decade + 9}-12-31&num_votes=5000,`), datasets],
  genre: ({ genre }) => [imdbSearch(`title_type=feature&genres=${imdbGenre[genre] || genre}&num_votes=5000,`), datasets],
  'oscar-best-picture': () => [wikipedia('Academy_Award_for_Best_Picture'), site('https://www.oscars.org/'), wikidata('Q102427')],
  'oscar-nominees': () => [wikipedia('Academy_Award_for_Best_Picture'), site('https://www.oscars.org/'), wikidata('Q102427')],
  'oscar-international': () => [wikipedia('Academy_Award_for_Best_International_Feature_Film'), site('https://www.oscars.org/'), wikidata('Q105304')],
  'oscar-animated': () => [wikipedia('Academy_Award_for_Best_Animated_Feature'), site('https://www.oscars.org/'), wikidata('Q106800')],
  'palme-dor': () => [wikipedia('Palme_d%27Or'), site('https://www.festival-cannes.com/'), wikidata('Q179808')],
  'golden-lion': () => [wikipedia('Golden_Lion'), site('https://www.labiennale.org/en/cinema'), wikidata('Q209459')],
  'golden-bear': () => [wikipedia('Golden_Bear'), site('https://www.berlinale.de/'), wikidata('Q154590')],
  criterion: () => [wikipedia('The_Criterion_Collection'), site('https://www.criterion.com/'), wikidata('Property:P12279')],
  'film-registry': () => [wikipedia('National_Film_Registry'), site('https://www.loc.gov/programs/national-film-preservation-board/film-registry/'), wikidata('Q823422')],
};

// listSources are a list's links; none for a list this UI does not know.
export function listSources(list, { decade = 0, genre = '' } = {}) {
  const f = sources[list];
  return f ? f({ decade: Number(decade), genre }) : [];
}
