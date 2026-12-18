import { currentLocale } from ".";

export function formatNumber(value: number): string {
  return new Intl.NumberFormat(currentLocale()).format(value);
}

export function formatFileSize(size: number): string {
  const formatted = (value: number) =>
    new Intl.NumberFormat(currentLocale(), {
      maximumFractionDigits: value < 10 && value % 1 !== 0 ? 1 : 0,
    }).format(value);
  if (size < 1024) return `${formatNumber(size)} B`;
  if (size < 1024 * 1024) return `${formatted(size / 1024)} KiB`;
  return `${formatted(size / (1024 * 1024))} MiB`;
}
