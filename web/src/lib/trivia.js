// A title's trivia, as its page shows it: facts grouped by kind, money
// worded short, an article's text cut into paragraphs. Pure, tested with
// `node --test`.

// kinds are the fact kinds in the order the page shows them.
export const kinds = ['award', 'nominated', 'based-on', 'set-in', 'filmed-in', 'follows', 'followed-by', 'budget', 'box-office'];

// groups gathers facts by kind, in kinds' order; a kind with no facts is
// left out, and one this page does not know too.
export function groups(facts = []) {
  const out = [];
  for (const kind of kinds) {
    const items = facts.filter((f) => f.kind === kind);
    if (items.length) out.push({ kind, items });
  }
  return out;
}

// money is an amount in a currency, short: "$60M", "‏60 מיליון $".
export function money(amount, currency, locale = 'en') {
  try {
    return new Intl.NumberFormat(locale, { style: 'currency', currency: currency || 'USD', notation: 'compact', maximumFractionDigits: 1 }).format(amount);
  } catch {
    return `${Math.round(amount).toLocaleString(locale)} ${currency || ''}`.trim();
  }
}

// paragraphs splits plain text at its line breaks, empty lines dropped.
export const paragraphs = (text = '') => text.split('\n').map((p) => p.trim()).filter(Boolean);
