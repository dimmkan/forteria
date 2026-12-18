import { cleanupRegistry } from "./fixture-registry";

export default async function fixtureTeardown() {
  await cleanupRegistry();
}
