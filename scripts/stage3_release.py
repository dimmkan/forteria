#!/usr/bin/env python3
import argparse
import ctypes
import datetime
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import time


def utc_now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


class WindowsJob:
    def __init__(self):
        from ctypes import wintypes

        class BasicLimit(ctypes.Structure):
            _fields_ = [
                ("PerProcessUserTimeLimit", ctypes.c_longlong),
                ("PerJobUserTimeLimit", ctypes.c_longlong),
                ("LimitFlags", wintypes.DWORD),
                ("MinimumWorkingSetSize", ctypes.c_size_t),
                ("MaximumWorkingSetSize", ctypes.c_size_t),
                ("ActiveProcessLimit", wintypes.DWORD),
                ("Affinity", ctypes.c_size_t),
                ("PriorityClass", wintypes.DWORD),
                ("SchedulingClass", wintypes.DWORD),
            ]

        class IOCounters(ctypes.Structure):
            _fields_ = [
                ("ReadOperationCount", ctypes.c_ulonglong),
                ("WriteOperationCount", ctypes.c_ulonglong),
                ("OtherOperationCount", ctypes.c_ulonglong),
                ("ReadTransferCount", ctypes.c_ulonglong),
                ("WriteTransferCount", ctypes.c_ulonglong),
                ("OtherTransferCount", ctypes.c_ulonglong),
            ]

        class ExtendedLimit(ctypes.Structure):
            _fields_ = [
                ("BasicLimitInformation", BasicLimit),
                ("IoInfo", IOCounters),
                ("ProcessMemoryLimit", ctypes.c_size_t),
                ("JobMemoryLimit", ctypes.c_size_t),
                ("PeakProcessMemoryUsed", ctypes.c_size_t),
                ("PeakJobMemoryUsed", ctypes.c_size_t),
            ]

        self._kernel32 = ctypes.WinDLL("kernel32", use_last_error=True)
        self._kernel32.CreateJobObjectW.argtypes = [ctypes.c_void_p, wintypes.LPCWSTR]
        self._kernel32.CreateJobObjectW.restype = wintypes.HANDLE
        self._kernel32.SetInformationJobObject.argtypes = [
            wintypes.HANDLE,
            ctypes.c_int,
            ctypes.c_void_p,
            wintypes.DWORD,
        ]
        self._kernel32.SetInformationJobObject.restype = wintypes.BOOL
        self._kernel32.AssignProcessToJobObject.argtypes = [wintypes.HANDLE, wintypes.HANDLE]
        self._kernel32.AssignProcessToJobObject.restype = wintypes.BOOL
        self._kernel32.TerminateJobObject.argtypes = [wintypes.HANDLE, wintypes.UINT]
        self._kernel32.TerminateJobObject.restype = wintypes.BOOL
        self._kernel32.CloseHandle.argtypes = [wintypes.HANDLE]
        self._kernel32.CloseHandle.restype = wintypes.BOOL
        self._extended_limit_type = ExtendedLimit
        self.handle = self._kernel32.CreateJobObjectW(None, None)
        if not self.handle:
            raise ctypes.WinError(ctypes.get_last_error())
        information = ExtendedLimit()
        information.BasicLimitInformation.LimitFlags = 0x2000
        if not self._kernel32.SetInformationJobObject(
            self.handle,
            9,
            ctypes.byref(information),
            ctypes.sizeof(information),
        ):
            error = ctypes.WinError(ctypes.get_last_error())
            self.close()
            raise error

    def assign(self, process):
        if not self._kernel32.AssignProcessToJobObject(self.handle, int(process._handle)):
            raise ctypes.WinError(ctypes.get_last_error())

    def terminate(self):
        if self.handle:
            self._kernel32.TerminateJobObject(self.handle, 1)

    def close(self):
        if self.handle:
            self._kernel32.CloseHandle(self.handle)
            self.handle = None


class Gate:
    def __init__(self, definition, evidence):
        self.name = definition["name"]
        self.command = definition["command"]
        self.timeout = float(definition["timeout"])
        self.environment = definition.get("env", {})
        self.cwd = definition.get("cwd")
        self.evidence = evidence
        self.log_path = evidence / f"{self.name}.log"
        self.process = None
        self.log = None
        self.job = None
        self.pid = None
        self.state = "PENDING"
        self.exit_code = None
        self.started_at = None
        self.finished_at = None
        self.started_monotonic = None
        self.deadline = None
        self.duration_seconds = None
        self.cleanup = None

    def start(self):
        environment = os.environ.copy()
        environment.update(self.environment)
        self.log = self.log_path.open("w", encoding="utf-8", errors="replace")
        options = {}
        if os.name == "nt":
            options["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
            self.job = WindowsJob()
        else:
            options["start_new_session"] = True
        try:
            self.process = subprocess.Popen(
                self.command,
                cwd=self.cwd,
                env=environment,
                stdout=self.log,
                stderr=subprocess.STDOUT,
                text=True,
                **options,
            )
            if self.job:
                self.job.assign(self.process)
        except Exception:
            if self.process and self.process.poll() is None:
                self.process.kill()
                self.process.wait()
            if self.job:
                self.job.close()
            self.log.close()
            raise
        self.pid = self.process.pid
        self.state = "RUNNING"
        self.started_at = utc_now()
        self.started_monotonic = time.monotonic()
        self.deadline = self.started_monotonic + self.timeout

    def poll(self):
        return self.process.poll()

    def finish(self, state, exit_code):
        if self.process.poll() is None:
            self.process.wait()
        self.exit_code = exit_code
        self.state = state
        self.finished_at = utc_now()
        self.duration_seconds = time.monotonic() - self.started_monotonic
        self._close_process_tree(False)
        self.log.close()

    def terminate(self, state):
        if self.process.poll() is None:
            self._terminate_process_tree()
            try:
                self.process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()
        self.exit_code = self.process.returncode
        self.state = state
        self.finished_at = utc_now()
        self.duration_seconds = time.monotonic() - self.started_monotonic
        self._close_process_tree(True)
        self.log.close()

    def _terminate_process_tree(self):
        if self.job:
            self.job.terminate()
        else:
            try:
                os.killpg(self.process.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass

    def _close_process_tree(self, already_terminated):
        if self.job:
            self.job.close()
            self.cleanup = "job_closed"
            return
        try:
            os.killpg(self.process.pid, 0)
        except ProcessLookupError:
            self.cleanup = "process_group_empty"
            return
        if not already_terminated:
            try:
                os.killpg(self.process.pid, signal.SIGTERM)
            except ProcessLookupError:
                self.cleanup = "process_group_empty"
                return
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            try:
                os.killpg(self.process.pid, 0)
            except ProcessLookupError:
                self.cleanup = "process_group_reaped"
                return
            time.sleep(0.05)
        try:
            os.killpg(self.process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        self.cleanup = "process_group_killed"

    def result(self):
        return {
            "name": self.name,
            "pid": self.pid,
            "state": self.state,
            "exit_code": self.exit_code,
            "started_at": self.started_at,
            "finished_at": self.finished_at,
            "duration_seconds": self.duration_seconds,
            "timeout_seconds": self.timeout,
            "log": self.log_path.name,
            "process_tree_cleanup": self.cleanup,
        }


class ReleaseRunner:
    def __init__(self, plan, evidence):
        self.plan = plan
        self.evidence = evidence
        self.run_id = plan["run_id"]
        self.policy = plan.get("failure_policy", "abort-and-wait")
        if self.policy not in {"abort-and-wait", "wait-all"}:
            raise ValueError("failure_policy must be abort-and-wait or wait-all")
        if not self.run_id:
            raise ValueError("run_id is required")
        self.evidence.mkdir(parents=True, exist_ok=True)
        self.result_path = self.evidence / "release-result.json"
        if self.result_path.exists():
            raise FileExistsError(f"release result already exists: {self.result_path}")
        self.events_path = self.evidence / "events.jsonl"
        self.gates = [Gate(definition, self.evidence) for definition in plan["gates"]]
        names = [gate.name for gate in self.gates]
        if len(names) != len(set(names)):
            raise ValueError("gate names must be unique")
        if any(gate.timeout <= 0 for gate in self.gates):
            raise ValueError("gate timeouts must be positive")
        self.state = "RUNNING"
        self.started_at = utc_now()
        self.started_monotonic = time.monotonic()
        self.ignored_after_abort = 0

    def event(self, event, gate=None, **values):
        record = {
            "timestamp": utc_now(),
            "run_id": self.run_id,
            "event": event,
            "state": self.state,
        }
        if gate:
            record.update({"gate": gate.name, "pid": gate.pid, "gate_state": gate.state})
        record.update(values)
        with self.events_path.open("a", encoding="utf-8") as output:
            output.write(json.dumps(record, sort_keys=True) + "\n")

    def run(self):
        self.event("release_started", gates=len(self.gates), failure_policy=self.policy)
        try:
            for gate in self.gates:
                gate.start()
                self.event("child_started", gate)
            while any(gate.state == "RUNNING" for gate in self.gates):
                progressed = False
                for gate in self.gates:
                    if gate.state != "RUNNING":
                        continue
                    return_code = gate.poll()
                    if return_code is not None:
                        self._complete(gate, return_code)
                        progressed = True
                        continue
                    if time.monotonic() >= gate.deadline:
                        self._timeout(gate)
                        progressed = True
                if not progressed:
                    time.sleep(0.02)
        except BaseException:
            self.state = "ABORTED"
            self.event("orchestrator_abort")
            for gate in self.gates:
                if gate.state == "RUNNING":
                    gate.terminate("ABORTED")
                    self.event("child_reaped", gate, exit_code=gate.exit_code)
            raise

        if self.state == "RUNNING":
            self.state = "PASS"
        result = self._result()
        self._write_final(result)
        self.event("release_finalized", completed=self._completed(), active_children=0)
        return result

    def _complete(self, gate, return_code):
        ignored = self.state == "ABORTED"
        if ignored:
            gate.finish("IGNORED_AFTER_ABORT", return_code)
            self.ignored_after_abort += 1
        elif return_code == 0:
            gate.finish("PASSED", return_code)
        else:
            gate.finish("FAILED", return_code)
        self.event("child_reaped", gate, exit_code=return_code, accepted_as_evidence=not ignored)
        if return_code != 0 and not ignored:
            if self.policy == "abort-and-wait":
                self.state = "ABORTED"
                self.event("abort_and_wait", gate)
            else:
                self.state = "FAIL"
                self.event("gate_failed_wait_all", gate)

    def _timeout(self, gate):
        self.state = "ABORTED"
        self.event("child_timeout", gate)
        gate.terminate("TIMED_OUT")
        self.event("child_reaped", gate, exit_code=gate.exit_code, accepted_as_evidence=True)
        for other in self.gates:
            if other.state == "RUNNING":
                other.terminate("IGNORED_AFTER_ABORT")
                self.ignored_after_abort += 1
                self.event("child_reaped", other, exit_code=other.exit_code, accepted_as_evidence=False)

    def _completed(self):
        return sum(gate.state != "RUNNING" and gate.state != "PENDING" for gate in self.gates)

    def _result(self):
        active = [gate.name for gate in self.gates if gate.state == "RUNNING" or gate.state == "PENDING"]
        if active:
            raise RuntimeError(f"cannot finalize with active children: {active}")
        return {
            "schema_version": 1,
            "run_id": self.run_id,
            "state": self.state,
            "failure_policy": self.policy,
            "started_at": self.started_at,
            "finished_at": utc_now(),
            "duration_seconds": time.monotonic() - self.started_monotonic,
            "counts": {
                "total": len(self.gates),
                "started": len(self.gates),
                "completed": self._completed(),
                "passed": sum(gate.state == "PASSED" for gate in self.gates),
                "failed": sum(gate.state == "FAILED" for gate in self.gates),
                "timed_out": sum(gate.state == "TIMED_OUT" for gate in self.gates),
                "ignored_after_abort": self.ignored_after_abort,
            },
            "active_children": 0,
            "finalized_after_children_reaped": True,
            "late_output_policy": "ignored_after_abort",
            "gates": [gate.result() for gate in self.gates],
        }

    def _write_final(self, result):
        temporary = self.evidence / f"release-result.{os.getpid()}.tmp"
        temporary.write_text(json.dumps(result, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        os.replace(temporary, self.result_path)
        summary = (
            f"STAGE3_RELEASE_STATE={result['state']}\n"
            f"RUN_ID={self.run_id}\n"
            f"COMPLETED={result['counts']['completed']}/{result['counts']['total']}\n"
            f"PASSED={result['counts']['passed']}\n"
            f"FAILED={result['counts']['failed']}\n"
            f"TIMED_OUT={result['counts']['timed_out']}\n"
            f"IGNORED_AFTER_ABORT={result['counts']['ignored_after_abort']}\n"
            "ACTIVE_CHILDREN=0\n"
        )
        (self.evidence / "result.txt").write_text(summary, encoding="utf-8")


def run_plan(plan, evidence):
    return ReleaseRunner(plan, Path(evidence)).run()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--plan", required=True)
    parser.add_argument("--evidence", required=True)
    arguments = parser.parse_args()
    plan = json.loads(Path(arguments.plan).read_text(encoding="utf-8"))
    result = run_plan(plan, arguments.evidence)
    print(json.dumps({"state": result["state"], "counts": result["counts"]}, sort_keys=True))
    return 0 if result["state"] == "PASS" else 1 if result["state"] == "FAIL" else 2


if __name__ == "__main__":
    sys.exit(main())
