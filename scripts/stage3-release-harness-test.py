#!/usr/bin/env python3
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import unittest

from stage3_release import run_plan


RUN_ID = os.environ.get("FORTERIA_E2E_RUN_ID", f"harness-{int(time.time())}-{os.getpid()}")
EVIDENCE = Path(
    os.environ.get(
        "FORTERIA_HARNESS_TEST_EVIDENCE",
        Path(__file__).resolve().parent.parent / ".cache" / "stage3-release-harness" / RUN_ID,
    )
)


def python_gate(name, source, timeout=10):
    return {
        "name": name,
        "command": [sys.executable, "-c", source],
        "timeout": timeout,
    }


def process_alive(pid):
    if os.name == "nt":
        import ctypes

        kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)
        handle = kernel32.OpenProcess(0x1000, False, pid)
        if not handle:
            return False
        code = ctypes.c_ulong()
        alive = bool(kernel32.GetExitCodeProcess(handle, ctypes.byref(code))) and code.value == 259
        kernel32.CloseHandle(handle)
        return alive
    try:
        os.kill(pid, 0)
        return True
    except ProcessLookupError:
        return False


class ReleaseHarnessTest(unittest.TestCase):
    def directory(self):
        path = EVIDENCE / self._testMethodName
        path.mkdir(parents=True, exist_ok=True)
        return path

    def test_normal_child_completion(self):
        evidence = self.directory()
        result = run_plan(
            {
                "run_id": f"{RUN_ID}-normal",
                "gates": [
                    python_gate("first", "print('FIRST_PASS')"),
                    python_gate("second", "print('SECOND_PASS')"),
                ],
            },
            evidence,
        )
        self.assertEqual(result["state"], "PASS")
        self.assertEqual(result["counts"]["completed"], 2)
        self.assertEqual(result["counts"]["passed"], 2)
        self.assertEqual(result["active_children"], 0)
        self.assertTrue(result["finalized_after_children_reaped"])
        self.assertIn("FIRST_PASS", (evidence / "first.log").read_text())
        self.assertIn("SECOND_PASS", (evidence / "second.log").read_text())

    def test_timeout_reaps_child_and_aborts_release(self):
        evidence = self.directory()
        result = run_plan(
            {
                "run_id": f"{RUN_ID}-timeout",
                "gates": [python_gate("hung", "import time; time.sleep(30)", timeout=0.25)],
            },
            evidence,
        )
        self.assertEqual(result["state"], "ABORTED")
        self.assertEqual(result["counts"]["timed_out"], 1)
        self.assertEqual(result["counts"]["completed"], 1)
        self.assertLess(result["duration_seconds"], 10)
        gate = result["gates"][0]
        self.assertEqual(gate["state"], "TIMED_OUT")
        self.assertFalse(process_alive(gate["pid"]))

    def test_late_pass_after_abort_is_not_release_evidence(self):
        evidence = self.directory()
        late_source = "import time; time.sleep(0.35); print('LATE_PASS_MUST_NOT_COUNT')"
        result = run_plan(
            {
                "run_id": f"{RUN_ID}-late",
                "failure_policy": "abort-and-wait",
                "gates": [
                    python_gate("failing", "import sys; sys.exit(7)"),
                    python_gate("late", late_source),
                ],
            },
            evidence,
        )
        self.assertEqual(result["state"], "ABORTED")
        self.assertEqual(result["counts"]["completed"], 2)
        self.assertEqual(result["counts"]["passed"], 0)
        self.assertEqual(result["counts"]["failed"], 1)
        self.assertEqual(result["counts"]["ignored_after_abort"], 1)
        self.assertEqual(result["gates"][1]["state"], "IGNORED_AFTER_ABORT")
        self.assertIn("LATE_PASS_MUST_NOT_COUNT", (evidence / "late.log").read_text())
        self.assertGreaterEqual(result["duration_seconds"], 0.3)
        self.assertTrue(result["finalized_after_children_reaped"])

    def test_one_failing_gate_among_parallel_wait_all(self):
        evidence = self.directory()
        result = run_plan(
            {
                "run_id": f"{RUN_ID}-parallel-failure",
                "failure_policy": "wait-all",
                "gates": [
                    python_gate("slow-a", "import time; time.sleep(0.2); print('A_PASS')"),
                    python_gate("failing", "import sys; sys.exit(9)"),
                    python_gate("slow-b", "import time; time.sleep(0.3); print('B_PASS')"),
                ],
            },
            evidence,
        )
        self.assertEqual(result["state"], "FAIL")
        self.assertEqual(result["counts"]["completed"], 3)
        self.assertEqual(result["counts"]["passed"], 2)
        self.assertEqual(result["counts"]["failed"], 1)
        self.assertEqual(result["active_children"], 0)
        self.assertGreaterEqual(result["duration_seconds"], 0.25)

    def test_no_untracked_process_tree_after_completion(self):
        evidence = self.directory()
        pid_path = evidence / "grandchild.pid"
        ready_path = evidence / "grandchild.ready"
        grandchild = (
            "import os,time; "
            f"open({str(ready_path)!r}, 'w').write(str(os.getpid())); "
            "time.sleep(30)"
        )
        leader = f"""
import os
import subprocess
import sys
import time
child = subprocess.Popen([sys.executable, '-c', {grandchild!r}])
open({str(pid_path)!r}, 'w').write(str(child.pid))
deadline = time.monotonic() + 5
while not os.path.exists({str(ready_path)!r}):
    if time.monotonic() > deadline:
        raise RuntimeError('grandchild not ready')
    time.sleep(0.01)
print('LEADER_PASS')
"""
        result = run_plan(
            {
                "run_id": f"{RUN_ID}-tree",
                "gates": [python_gate("tree", leader)],
            },
            evidence,
        )
        self.assertEqual(result["state"], "PASS")
        pid = int(pid_path.read_text())
        deadline = time.monotonic() + 5
        while process_alive(pid) and time.monotonic() < deadline:
            time.sleep(0.05)
        self.assertFalse(process_alive(pid), f"untracked grandchild still running: {pid}")
        self.assertEqual(result["active_children"], 0)


if __name__ == "__main__":
    EVIDENCE.mkdir(parents=True, exist_ok=True)
    suite = unittest.defaultTestLoader.loadTestsFromTestCase(ReleaseHarnessTest)
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    summary = {
        "state": "PASS" if result.wasSuccessful() else "FAIL",
        "tests": result.testsRun,
        "failures": len(result.failures),
        "errors": len(result.errors),
        "evidence": str(EVIDENCE),
    }
    (EVIDENCE / "result.json").write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(summary, sort_keys=True))
    sys.exit(0 if result.wasSuccessful() else 1)
