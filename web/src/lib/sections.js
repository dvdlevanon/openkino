// The app's sections, in the order the top bar and the phone's tab bar
// show them, each with its icon (a 24×24 stroke path) and whether a path
// belongs to it.
import { links } from './paths.js';

export const sections = [
  { key: 'nav.home', href: () => links.home(), on: (p) => p === '/', icon: 'M3 11l9-7 9 7v9h-6v-6H9v6H3z' },
  { key: 'nav.later', short: 'nav.later-short', href: () => links.later(), on: (p) => p === '/later', icon: 'M6 3h12v18l-6-4.5L6 21z' },
  { key: 'nav.browse', href: () => links.browse(), on: (p) => p === '/browse', icon: 'M4 6h16M4 12h16M4 18h10' },
  { key: 'nav.series', href: () => links.series(), on: (p) => p === '/series', icon: 'M3 7h18v12H3zM8 3l4 4 4-4' },
  { key: 'nav.journeys', href: () => links.journeys(), on: (p) => p.startsWith('/journey'), icon: 'M3 18c3 0 4-3 6-6s3-6 6-6h6M17 2l4 4-4 4M3 6h3M9 18h12' },
  { key: 'nav.shelves', href: () => links.shelves(), on: (p) => p.startsWith('/shel'), icon: 'M3 4h18M3 12h18M3 20h18M6 4v8M10 4v8M15 12v8M19 12v8' },
  { key: 'nav.people', href: () => links.people(), on: (p) => p === '/people', icon: 'M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2 21v-1a7 7 0 0 1 14 0v1M16 3.5a4 4 0 0 1 0 7M18 14a6 6 0 0 1 4 6v1' },
];
