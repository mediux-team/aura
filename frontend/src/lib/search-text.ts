// Keep this file the same as backend/searchtext/searchtext.go

// Letters and punctuation that don't split into a plain character and an accent
const PLAIN_CHARACTERS: Record<string, string> = {
  ß: "ss",
  æ: "ae",
  œ: "oe",
  ø: "o",
  đ: "d",
  ð: "d",
  ł: "l",
  ħ: "h",
  ı: "i",
  þ: "th",
  "×": "x",
  "‘": "'",
  "’": "'",
  "‛": "'",
  ʻ: "'",
  ʼ: "'",
  "“": '"',
  "”": '"',
  "„": '"',
  "‐": "-",
  "‑": "-",
  "‒": "-",
  "–": "-",
  "—": "-",
  "―": "-",
  "−": "-",
  "·": "-",
};

// foldText returns the text in lower case with plain characters, so "Shōgun" becomes "shogun"
export const foldText = (text: string): string =>
  text
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^ -~]/g, (char) => PLAIN_CHARACTERS[char] ?? char);

// normalizeText is foldText without punctuation, only letters, numbers, underscores and spaces
export const normalizeText = (text: string): string => foldText(text).replace(/[^\p{L}\p{M}\p{N}_\s]/gu, "");

const escapeRegExp = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// splitByWords splits the text at the words of the search. The odd parts are the ones that match.
export const splitByWords = (text: string, query: string): string[] => {
  const words = foldText(query).split(/\s+/).filter(Boolean).map(escapeRegExp);
  if (words.length === 0) return [text];

  // Where each folded character is in the text, as one like æ becomes two
  let folded = "";
  const starts: number[] = [];
  let position = 0;
  for (const char of text) {
    const plain = foldText(char);
    folded += plain;
    for (let i = 0; i < plain.length; i++) starts.push(position);
    position += char.length;
  }
  starts.push(text.length);

  const parts: string[] = [];
  let last = 0;
  for (const match of folded.matchAll(new RegExp(words.join("|"), "g"))) {
    const start = Math.max(starts[match.index], last);
    // A match that ends inside a character takes all of it
    let end = match.index + match[0].length;
    while (end < folded.length && starts[end] === starts[end - 1]) end++;
    if (starts[end] <= start) continue;
    parts.push(text.slice(last, start), text.slice(start, starts[end]));
    last = starts[end];
  }
  return [...parts, text.slice(last)];
};
