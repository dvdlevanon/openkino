// The people browser's index: people grouped by the first letter of their
// name, for a bar that jumps to a letter. Pure, tested with `node --test`.

// letterOf is a name's index letter: its first letter without accents, in
// capitals ("É" files under "E"); a name that starts with no letter files
// under "#".
export function letterOf(name) {
  const first = [...(name || '').trim().normalize('NFD').replace(/\p{M}/gu, '')][0] || '';
  return /\p{L}/u.test(first) ? first.toLocaleUpperCase('en') : '#';
}

// groupByLetter splits a list (already in name order) into
// [{ letter, people }] in the order the letters first come.
export function groupByLetter(people) {
  const groups = [];
  let cur = null;
  for (const p of people) {
    const l = letterOf(p.name);
    if (!cur || cur.letter !== l) {
      cur = groups.find((g) => g.letter === l);
      if (!cur) groups.push((cur = { letter: l, people: [] }));
    }
    cur.people.push(p);
  }
  return groups;
}

// The bar's letters: A to Z always (those with nobody greyed out), then
// any other letters people's names start with (Hebrew, say), then "#".
const latin = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ'];
export function barLetters(groups) {
  const have = new Set(groups.map((g) => g.letter));
  const others = groups.map((g) => g.letter).filter((l) => l !== '#' && !latin.includes(l));
  const all = [...latin, ...others];
  if (have.has('#')) all.push('#');
  return all.map((letter) => ({ letter, on: have.has(letter) }));
}
