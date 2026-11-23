// The encode queue's order. Pure functions, tested with `node --test`.

// toFront moves the ids for which pick is true to the front, keeping the
// order among them and among the rest.
export function toFront(ids, pick) {
  return [...ids.filter(pick), ...ids.filter((id) => !pick(id))];
}

// move moves the id at index i by delta places (-1 up, 1 down), within the list.
export function move(ids, i, delta) {
  const j = Math.max(0, Math.min(ids.length - 1, i + delta));
  if (i < 0 || i >= ids.length || i === j) return ids.slice();
  const out = ids.slice();
  const [id] = out.splice(i, 1);
  out.splice(j, 0, id);
  return out;
}

// duration is a length for people: "2h 05m", "45m", "under a minute".
export function duration(ms) {
  const min = Math.round(ms / 60000);
  if (min < 1) return 'under a minute';
  if (min < 60) return `${min}m`;
  return `${Math.floor(min / 60)}h ${String(min % 60).padStart(2, '0')}m`;
}

// size is a file size: "4.1 GB", "350 MB".
export function size(bytes) {
  if (bytes >= 2 ** 30) return `${(bytes / 2 ** 30).toFixed(1)} GB`;
  return `${Math.round(bytes / 2 ** 20)} MB`;
}
