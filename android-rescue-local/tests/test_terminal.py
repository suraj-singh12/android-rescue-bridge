"""PTY terminal lifecycle tests using a local shell; no Android device is contacted."""
import base64
import os
import tempfile
import sys
import time
import unittest
from pathlib import Path

from rescue_app.terminal import OUTPUT_CAPACITY, TerminalManager, TerminalSession, TerminalState, sanitize_output


def wait_for(predicate, timeout=4):
    deadline = time.time() + timeout
    while time.time() < deadline:
        if predicate():
            return True
        time.sleep(0.02)
    return False


class TerminalTests(unittest.TestCase):
    def make_manager(self):
        manager = TerminalManager()
        self.addCleanup(manager.shutdown)
        return manager

    def shell(self, manager, generation=0):
        # The local fixture needs a controlling PTY for foreground signals.
        bootstrap = "printf '%s\\n' local-ready; exec /bin/sh -i"
        wrapper = "import fcntl, os, sys, termios; fcntl.ioctl(0, termios.TIOCSCTTY, 0); os.execv('/bin/sh', ['sh','-c',sys.argv[1]])"
        session = manager.create_session("synthetic", command=[sys.executable, "-c", wrapper, bootstrap],
                                         startup_marker="local-ready", generation=generation)
        self.assertTrue(wait_for(lambda: session.state == TerminalState.READY), session.snapshot())
        self.assertNotIn("local-ready", session.scrollback)
        return session

    def test_sanitize_removes_escape_sequences_preserving_text(self):
        self.assertEqual(sanitize_output("\x1b[31mred\x1b[0m\nnext\x07"), "red\nnext")

    def test_split_csi_sequence_does_not_leave_visible_residue(self):
        manager = self.make_manager()
        session = self.shell(manager)
        session.append("\x1b")
        session.append("[Kprogress\n")
        self.assertIn("progress", session.scrollback)
        self.assertNotIn("[Kprogress", session.scrollback)
        manager.close_session(session.id)

    def test_split_csi_before_newline_preserves_line_break(self):
        manager = self.make_manager()
        session = self.shell(manager)
        session.append("first\x1b")
        session.append("[K\nsecond\n")
        self.assertIn("\nsecond", session.scrollback)
        manager.close_session(session.id)

    def test_unfinished_escape_buffer_is_bounded(self):
        manager = self.make_manager()
        session = self.shell(manager)
        session.append("\x1b[" + "1" * 5000)
        self.assertLessEqual(len(session._pending_escape), 4096)
        manager.close_session(session.id)

    def test_interactive_shell_input_output_history_and_search(self):
        manager = self.make_manager()
        session = self.shell(manager)
        self.assertTrue(manager.write(session.id, "printf 'terminal-marker\\n'\n"))
        self.assertTrue(wait_for(lambda: "terminal-marker" in session.scrollback))
        self.assertTrue(wait_for(lambda: "printf 'terminal-marker\\n'" in session.command_history))
        hits = manager.search_scrollback(session.id, "terminal-marker")
        self.assertTrue(hits)
        out = Path(tempfile.mkdtemp()) / "scrollback.txt"
        self.assertTrue(manager.export_scrollback(session.id, str(out)))
        self.assertIn("terminal-marker", out.read_text())
        manager.close_session(session.id)

    def test_multiple_sessions_have_independent_lifecycle(self):
        manager = self.make_manager()
        first = self.shell(manager)
        second = self.shell(manager)
        self.assertTrue(manager.write(first.id, "printf 'one\\n'\n"))
        self.assertTrue(manager.write(second.id, "printf 'two\\n'\n"))
        self.assertTrue(wait_for(lambda: "one" in first.scrollback and "two" in second.scrollback))
        manager.close_session(first.id)
        self.assertTrue(wait_for(lambda: first.process is None or first.process.poll() is not None))
        self.assertIsNone(second.process.poll())
        self.assertTrue(manager.write(second.id, "printf 'still-running\\n'\n"))
        self.assertTrue(wait_for(lambda: "still-running" in second.scrollback))
        manager.close_session(second.id)

    def test_ctrl_c_interrupts_only_current_shell_command(self):
        manager = self.make_manager()
        session = self.shell(manager)
        other = self.shell(manager)
        self.assertTrue(manager.write(session.id, "sh -c 'printf \"run%s\\n\" ning; exec sleep 30'\n"))
        # Interrupt the command itself. Between taking the terminal and exec a shell's child is not stopped by Ctrl-C,
        # so wait for the command's own output instead of assuming it started in time.
        shell = os.getpgid(session.process.pid)
        self.assertTrue(wait_for(lambda: "\nrunning\n" in session.scrollback), session.scrollback[-400:])
        self.assertNotEqual(os.tcgetpgrp(session.master_fd), shell)
        self.assertTrue(manager.interrupt(session.id))
        self.assertTrue(wait_for(lambda: os.tcgetpgrp(session.master_fd) == shell), session.scrollback[-400:])
        self.assertIsNone(session.process.poll())
        self.assertIsNone(other.process.poll())
        self.assertTrue(manager.write(session.id, "printf 'after-interrupt\\n'\n"))
        self.assertTrue(wait_for(lambda: "\nafter-interrupt\n" in session.scrollback), session.scrollback[-400:])
        manager.close_session(session.id)
        manager.close_session(other.id)

    def test_startup_is_gated_until_remote_marker_and_preserves_initial_output(self):
        manager = self.make_manager()
        session = manager.create_session("synthetic", command=[sys.executable, "-u", "-c",
            "import time; print('initial diagnostic'); time.sleep(.15); print('local-ready'); time.sleep(2)"],
            startup_marker="local-ready", generation=12)
        self.assertEqual(session.state, TerminalState.STARTING)
        self.assertFalse(manager.write(session.id, "unverified\n", 12))
        self.assertTrue(wait_for(lambda: session.state == TerminalState.READY))
        self.assertIn("initial diagnostic", session.scrollback)
        self.assertNotIn("local-ready", session.scrollback)
        self.assertFalse(manager.write(session.id, "old generation\n", 11))
        self.assertFalse(manager.resize(session.id, 80, 24, 11))
        self.assertFalse(manager.interrupt(session.id, 11))

    def test_startup_timeout_and_spawn_failure_are_read_only(self):
        manager = TerminalManager(startup_timeout=0.15)
        self.addCleanup(manager.shutdown)
        session = manager.create_session("synthetic", command=[sys.executable, "-c", "import time; time.sleep(30)"],
                                         startup_marker="not-delivered")
        self.assertTrue(wait_for(lambda: session.state == TerminalState.FAILED and session.master_fd is None))
        self.assertIn("timed out", session.error)
        self.assertFalse(manager.write(session.id, "unavailable\n"))
        self.assertTrue(wait_for(lambda: session.process.poll() is not None))
        failed = manager.create_session("synthetic", command=["/nonexistent/rescue-test-shell"])
        self.assertEqual(failed.state, TerminalState.FAILED)
        self.assertIn(failed, manager.list())

    def test_generation_loss_retains_output_and_only_ends_target_sessions(self):
        manager = self.make_manager()
        old = self.shell(manager, 11)
        other = self.shell(manager, 12)
        self.assertTrue(manager.write(old.id, "echo before-loss\n", 11))
        self.assertTrue(wait_for(lambda: "\nbefore-loss\n" in old.scrollback))
        manager.disconnect_generation(11)
        self.assertEqual(old.state, TerminalState.DISCONNECTED)
        self.assertIn("before-loss", old.scrollback)
        self.assertFalse(manager.write(old.id, "no-replay\n", 11))
        self.assertEqual(other.state, TerminalState.READY)
        self.assertTrue(wait_for(lambda: old.process.poll() is not None))

    def test_closed_transport_is_not_misrepresented_as_running(self):
        manager = self.make_manager()
        session = manager.create_session("synthetic", command=["/bin/sh", "-c", "exit 7"])
        self.assertTrue(wait_for(lambda: session.state in (TerminalState.CLOSED, TerminalState.DISCONNECTED, TerminalState.FAILED)))
        self.assertNotEqual(session.state, TerminalState.READY)
        self.assertIsNone(session.master_fd)
        self.assertFalse(manager.write(session.id, "echo no-replay\n"))

    def test_utf8_characters_split_across_pty_reads_remain_searchable(self):
        manager = self.make_manager()
        script = (
            "import sys,time; "
            "sys.stdout.buffer.write(bytes([0xE2])); sys.stdout.buffer.flush(); time.sleep(.15); "
            "sys.stdout.buffer.write(bytes([0x82,0xAC,0x0A])); sys.stdout.buffer.flush()"
        )
        session = manager.create_session("synthetic", command=["/usr/bin/env", "python3", "-u", "-c", script])
        self.assertTrue(wait_for(lambda: "€" in session.scrollback))
        self.assertTrue(manager.search_scrollback(session.id, "€"))
        self.assertTrue(wait_for(lambda: session.state in (TerminalState.CLOSED, TerminalState.DISCONNECTED, TerminalState.FAILED)))

    def test_raw_output_is_ordered_and_preserves_terminal_controls(self):
        manager = self.make_manager()
        script = ("import os,time,tty; tty.setraw(1); "
                  "os.write(1, b'ready-fixture\\r\\nfirst\\r\\x1b['); time.sleep(.08); "
                  "os.write(1, b'K\\xe2'); time.sleep(.08); os.write(1, b'\\x82\\xac\\x08')")
        session = manager.create_session("test", command=[sys.executable, "-c", script],
                                         startup_marker="ready-fixture", generation=7)
        cursor = {"id": session.id, "generation": 7, "offset": 0, "state": "starting"}
        received = bytearray()
        while cursor["state"] in {"starting", "ready"}:
            rows = manager.poll_output([cursor])
            if rows:
                row = rows[0]
                data = base64.b64decode(row["data"])
                received.extend(data)
                self.assertEqual(row["offset"], cursor["offset"] + len(data))
                cursor.update(offset=row["offset"], state=row["state"])
        self.assertEqual(received, b"first\r\x1b[K\xe2\x82\xac\x08")
        self.assertNotIn("ready-fixture", session.scrollback)
        self.assertTrue(manager.poll_output([{**cursor, "generation": 8}])[0]["gap"])

    def test_output_overflow_is_explicit_and_bounded(self):
        session = TerminalSession("test")
        session.append_raw(b"x" * (OUTPUT_CAPACITY + 2))
        self.assertEqual(len(session._raw), OUTPUT_CAPACITY)
        self.assertTrue(session.read_output(0)["gap"])
        row = session.read_output(2)
        self.assertFalse(row.get("gap", False))
        self.assertGreater(row["offset"], 2)

    def test_resize_signals_pty_child_without_a_controlling_terminal(self):
        manager = self.make_manager()
        script = (
            "import fcntl, signal, struct, termios, time; "
            "signal.signal(signal.SIGWINCH, lambda *_: print(struct.unpack('HHHH', "
            "fcntl.ioctl(0, termios.TIOCGWINSZ, bytes(8)))[:2], flush=True)); "
            "print('resize-fixture-ready', flush=True); time.sleep(10)"
        )
        session = manager.create_session("synthetic", command=[sys.executable, "-c", script],
                                         startup_marker="resize-fixture-ready")
        self.assertTrue(wait_for(lambda: session.state == TerminalState.READY))
        self.assertTrue(manager.resize(session.id, 105, 31))
        self.assertTrue(wait_for(lambda: "(31, 105)" in session.scrollback))


if __name__ == "__main__":
    unittest.main()
