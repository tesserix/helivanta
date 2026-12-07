export function localWebPort(value, fallback) {
  if (value === undefined) return fallback;
  if (!/^[0-9]{4,5}$/.test(value) || Number(value) < 1024 || Number(value) > 65535)
    throw new Error("Invalid local browser fixture port");
  return Number(value);
}
