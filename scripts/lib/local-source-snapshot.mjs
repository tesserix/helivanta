import {
  copyFileSync,
  existsSync,
  lstatSync,
  mkdirSync,
  readFileSync,
  readlinkSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";

function validSourceRevision(value) {
  return (
    typeof value === "string" &&
    [40, 46].includes(value.length) &&
    /^[a-f0-9]{40}(?:-dirty)?$/.test(value)
  );
}

export function readLocalSourceRevision(target) {
  const revision = readFileSync(path.join(target, ".local-qa/source-revision"), "utf8");
  if (!validSourceRevision(revision)) throw new Error("Invalid local source revision");
  return revision;
}

export function snapshotLocalSource(source, target, files, revision) {
  if (revision !== undefined && !validSourceRevision(revision))
    throw new Error("Invalid local source revision");
  mkdirSync(target, { recursive: true, mode: 0o700 });
  const state = path.join(target, ".local-qa");
  mkdirSync(state, { recursive: true, mode: 0o700 });
  const manifest = path.join(state, "source-files.json");
  const previous = existsSync(manifest) ? JSON.parse(readFileSync(manifest, "utf8")) : [];
  const excluded = (file) =>
    /^(?:\.git|\.local-qa|output|dev\/zitadel\/secrets)(?:\/|$)/.test(file) ||
    (path.basename(file).startsWith(".env") && path.basename(file) !== ".env.example");
  for (const file of [...files, ...previous]) {
    if (path.isAbsolute(file) || file.split(/[\\/]/).includes(".."))
      throw new Error("Invalid local source path");
  }
  const included = files.filter((file) => !excluded(file) && existsSync(path.join(source, file)));
  const current = new Set(included);
  for (const file of previous)
    if (!current.has(file) && !excluded(file)) rmSync(path.join(target, file), { force: true });
  for (const file of included) {
    const from = path.join(source, file),
      to = path.join(target, file);
    if (!existsSync(from)) continue;
    const info = lstatSync(from);
    if (info.isSymbolicLink()) {
      const destination = readlinkSync(from);
      const resolved = path.resolve(path.dirname(from), destination);
      if (!resolved.startsWith(`${source}${path.sep}`)) continue;
      mkdirSync(path.dirname(to), { recursive: true });
      if (!existsSync(to)) symlinkSync(destination, to);
    } else if (info.isFile()) {
      mkdirSync(path.dirname(to), { recursive: true });
      copyFileSync(from, to);
    }
  }
  writeFileSync(manifest, JSON.stringify(included), { mode: 0o600 });
  if (revision !== undefined)
    writeFileSync(path.join(state, "source-revision"), revision, { mode: 0o600 });
}
