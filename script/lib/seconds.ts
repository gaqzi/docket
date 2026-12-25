// seconds rounds ms to the nearest 0.1 s, a half upwards.
export function seconds(ms: number): string {
  return (Math.round(ms / 100) / 10).toFixed(1);
}
