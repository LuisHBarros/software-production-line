const units: Record<string, number> = { h: 3600, m: 60, s: 1 };

/** Reads a duration such as `1h30m` and returns its seconds. */
export function parse(text: string): number {
  let seconds = 0;
  for (const [, amount, unit] of text.matchAll(/(\d+)([hms])/g)) {
    seconds += Number(amount) * units[unit];
  }
  return seconds;
}
