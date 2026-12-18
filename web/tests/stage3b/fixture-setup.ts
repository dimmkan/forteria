import { existsSync } from "node:fs";
import {
  isolationSnapshot,
  ownerSession,
  registryPath,
  writeIsolationEvidence,
} from "./fixture-registry";

export default async function fixtureSetup() {
  if (existsSync(registryPath)) {
    throw new Error(
      `Stage 3B fixture registry already exists: ${registryPath}`,
    );
  }
  const { api } = await ownerSession();
  try {
    const snapshot = await isolationSnapshot(api);
    writeIsolationEvidence("before", snapshot);
    if (snapshot.matches.length !== 0) {
      throw new Error(
        `Stage 3B target contains current or previous locale fixtures: ${JSON.stringify(snapshot.matches)}`,
      );
    }
  } finally {
    await api.dispose();
  }
}
