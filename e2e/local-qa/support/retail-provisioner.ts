import { execFileSync } from "node:child_process";
import {
  existsSync,
  lstatSync,
  readFileSync,
  realpathSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import path from "node:path";
import { localDocker, readRetailRuntime } from "./retail-api-restart.ts";

type Snapshot = {
  id: string;
  image: string;
  revision: string;
  startedAt: string;
  running: boolean;
  paused: boolean;
};
export type ProvisionerControl = {
  candidateRevision: string;
  inspect: () => Snapshot;
  command: (operation: "pause" | "unpause" | "start", id: string) => void;
  save: (receipt: Snapshot) => void;
  load: () => Snapshot | undefined;
  clear: () => void;
};
const receiptName = ".local-qa/provisioner-pause.json";
function snapshot(value: unknown, revision: string): Snapshot {
  if (!value || typeof value !== "object" || Array.isArray(value))
    throw new Error("Invalid isolated provisioner capture");
  const s = value as Partial<Snapshot>;
  const fields = ["id", "image", "revision", "startedAt", "running", "paused"];
  if (
    Object.keys(s).length !== fields.length ||
    !Object.keys(s).every((key) => fields.includes(key)) ||
    typeof s.id !== "string" ||
    !/^[a-f0-9]{12,64}$/.test(s.id) ||
    typeof s.image !== "string" ||
    !/^sha256:[a-f0-9]{64}$/.test(s.image) ||
    !/^[a-f0-9]{40}$/.test(revision) ||
    s.revision !== revision ||
    typeof s.startedAt !== "string" ||
    s.startedAt.length > 64 ||
    !/^\d{4}-\d{2}-\d{2}T/.test(s.startedAt) ||
    typeof s.running !== "boolean" ||
    typeof s.paused !== "boolean"
  )
    throw new Error("Isolated provisioner identity or source changed");
  return s as Snapshot;
}
function ownedControl(): ProvisionerControl {
  try {
    const checkout = realpathSync(process.cwd());
    const root = realpathSync(path.join(checkout, ".local-qa/compose-workspace"));
    if (root !== path.join(checkout, ".local-qa/compose-workspace"))
      throw new Error("Unexpected isolated workspace");
    const candidateRevision = execFileSync("git", ["rev-parse", "HEAD"], {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
      timeout: 5000,
    }).trim();
    if (!/^[a-f0-9]{40}$/.test(candidateRevision)) throw new Error("Unknown candidate source");
    const docker = localDocker();
    const file = path.join(checkout, receiptName);
    return {
      candidateRevision,
      inspect() {
        try {
          const ids = docker([
            "ps",
            "-aq",
            "--filter",
            "label=com.docker.compose.project=helivanta-local",
            "--filter",
            `label=com.docker.compose.project.working_dir=${root}`,
            "--filter",
            "label=com.docker.compose.service=identity-provisioner",
          ])
            .split(/\s+/)
            .filter(Boolean);
          if (ids.length !== 1 || !/^[a-f0-9]{12,64}$/.test(ids[0]!))
            throw new Error("Ambiguous controller");
          const id = ids[0]!;
          const state = JSON.parse(docker(["inspect", "--format", "{{json .State}}", id]));
          return snapshot(
            {
              id,
              image: docker(["inspect", "--format", "{{.Image}}", id]),
              revision: docker([
                "inspect",
                "--format",
                '{{index .Config.Labels "app.helivanta.local.source-revision"}}',
                id,
              ]),
              startedAt: state.StartedAt,
              running: state.Running,
              paused: state.Paused,
            },
            candidateRevision,
          );
        } catch {
          throw new Error("Could not verify the exact task-owned provisioner");
        }
      },
      command(operation, id) {
        try {
          docker([operation, id]);
        } catch {
          throw new Error("Task-owned provisioner command failed");
        }
      },
      save(receipt) {
        writeFileSync(file, JSON.stringify(snapshot(receipt, candidateRevision)), {
          mode: 0o600,
          flag: "wx",
        });
      },
      load() {
        if (!existsSync(file)) return;
        const stat = lstatSync(file);
        if (
          !stat.isFile() ||
          stat.isSymbolicLink() ||
          stat.size > 2048 ||
          (stat.mode & 0o077) !== 0 ||
          stat.uid !== process.getuid?.()
        )
          throw new Error("Unsafe isolated provisioner capture");
        return snapshot(JSON.parse(readFileSync(file, "utf8")), candidateRevision);
      },
      clear() {
        if (existsSync(file)) unlinkSync(file);
      },
    };
  } catch {
    throw new Error("Provisioner control requires this checkout's isolated Unix runtime");
  }
}
function restoreCaptured(control: ProvisionerControl, receipt: Snapshot) {
  const original = snapshot(receipt, control.candidateRevision);
  const same = () => {
    const current = snapshot(control.inspect(), control.candidateRevision);
    if (current.id !== original.id || current.image !== original.image)
      throw new Error("Refusing to restore a replacement provisioner");
    return current;
  };
  let current = same();
  if (current.paused) {
    control.command("unpause", original.id);
    current = same();
  }
  if (!current.running) {
    control.command("start", original.id);
    current = same();
  }
  if (!current.running || current.paused) throw new Error("Original provisioner did not recover");
  control.clear();
}
export function restoreRetailProvisioner(control?: ProvisionerControl): boolean {
  if (!control && !existsSync(path.resolve(receiptName))) return false;
  control ??= ownedControl();
  const receipt = control.load();
  if (!receipt) return false;
  restoreCaptured(control, receipt);
  return true;
}
export async function withPausedRetailProvisioner<T>(
  action: (resume: () => void) => Promise<T>,
  control?: ProvisionerControl,
): Promise<T> {
  if (!control) {
    const runtime = readRetailRuntime();
    if (
      runtime.services.length !== 4 ||
      runtime.services.some((service) => service.revision !== runtime.candidateRevision)
    )
      throw new Error("Provisioner interruption requires coherent candidate runtime images");
    control = ownedControl();
    if (control.candidateRevision !== runtime.candidateRevision)
      throw new Error("Provisioner candidate source changed");
  }
  const original = snapshot(control.inspect(), control.candidateRevision);
  if (!original.running || original.paused)
    throw new Error("Provisioner must initially be running and unpaused");
  control.save(original);
  let restored = false;
  const resume = () => {
    if (restored) return;
    restoreCaptured(control, original);
    restored = true;
  };
  try {
    control.command("pause", original.id);
    const paused = snapshot(control.inspect(), control.candidateRevision);
    if (
      paused.id !== original.id ||
      paused.image !== original.image ||
      !paused.running ||
      !paused.paused
    )
      throw new Error("Original provisioner did not pause");
    return await action(resume);
  } finally {
    resume();
  }
}
