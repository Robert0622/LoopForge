import { createContext } from "react";
import { activityFace } from "./activity.js";

// Provides artifact lookup and preview opening inside LOOP node transcripts,
// activity traces, and markdown replies so generated files can be opened
// directly where they were created as well as from the deliverables summary
// and side panel.
export const ArtifactLinks = createContext(null);

function normalizePath(value) {
  return String(value || "")
    .trim()
    .replace(/^['"`(<\[]+|['"`.,;:!?)>\]]+$/g, "")
    .replace(/^file:\/\//i, "")
    .replace(/^\/+workspace\//, "")
    .replace(/^\.\//, "");
}

function basename(path) {
  const clean = normalizePath(path);
  const slash = clean.lastIndexOf("/");
  return slash >= 0 ? clean.slice(slash + 1) : clean;
}

// Several nodes can publish the same path (each defaults to result.md). A
// path that names more than one artifact is ambiguous: prefer the current
// node's own files, and give up if that still leaves more than one.
function only(matches) {
  const unique = [...new Map(matches.map((item) => [item.id ?? item.path ?? item.name, item])).values()];
  if (unique.length === 1) return unique[0];
  const own = unique.filter((item) => item.own);
  return own.length === 1 ? own[0] : null;
}

export function matchArtifactForPath(raw, artifacts = []) {
  const candidate = normalizePath(raw);
  if (!candidate || !artifacts?.length || /\s/.test(candidate)) return null;
  const exact = artifacts.filter(
    (item) =>
      normalizePath(item.path) === candidate ||
      normalizePath(item.name) === candidate,
  );
  if (exact.length) return only(exact);
  if (!candidate.includes("/")) {
    return only(
      artifacts.filter((item) => basename(item.path || item.name) === candidate),
    );
  }
  return null;
}

// Only a step that writes a file gets the link. Thinking, narration, reads
// and commands that merely mention the path (ls docs/plan.md) do not.
function writesFile(step) {
  if (step.kind !== "tool") return false;
  const face = activityFace(step);
  return face.kind === "edit" || /publish_artifact/i.test(step.tool || "");
}

export function matchArtifactForStep(step, artifacts = []) {
  if (!step || !artifacts?.length || !writesFile(step)) return null;
  const raw = [step.detail, step.text].filter(Boolean).join(" ");
  if (!raw) return null;
  const byPath = artifacts.filter((artifact) => {
    const path = normalizePath(artifact.path || artifact.name);
    return path && raw.includes(path);
  });
  if (byPath.length) return only(byPath);
  return only(
    artifacts.filter((artifact) => {
      const base = basename(artifact.path || artifact.name);
      return base && base.includes(".") && raw.includes(base);
    }),
  );
}
