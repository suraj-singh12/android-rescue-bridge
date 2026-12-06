"""PTY terminal lifecycle tests using a local shell; no Android device is contacted."""
import os
import tempfile
import time
import unittest
from pathlib import Path

from rescue_app.terminal import TerminalManager, TerminalState, sanitize_output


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

    def test_sanitize_removes_escape_sequences_preserving_text(self):
        self.assertEqual(sanitize_output("\x1b[31mred\x1b[0m\nnext\x07"), "red\nnext")

    def test_split_csi_sequence_does_not_leave_visible_residue(self):
        manager = self.make_manager()
        session = manager.create_session("synthetic", command=["/bin/sh"])
        session.append("\x1b")
        session.append("[Kprogress\n")
        self.assertIn("progress", session.scrollback)
        self.assertNotIn("[Kprogress", session.scrollback)
        manager.close_session(session.id)

    def test_split_csi_before_newline_preserves_line_break(self):
        manager = self.make_manager()
        session = manager.create_session("synthetic", command=["/bin/sh"])
        session.append("first\x1b")
        session.append("[K\nsecond\n")
        self.assertIn("\nsecond", session.scrollback)
        manager.close_session(session.id)

    def test_unfinished_escape_buffer_is_bounded(self):
        manager = self.make_manager()
        session = manager.create_session("synthetic", command=["/bin/sh"])
        session.append("\x1b[" + "1" * 5000)
        self.assertLessEqual(len(session._pending_escape), 4096)
        manager.close_session(session.id)

    def test_interactive_shell_input_output_history_and_search(self):
        manager = self.make_manager()
        session = manager.create_session("synthetic", command=["/bin/sh"])
        self.assertTrue(manager.write(session.id, "printf 'terminal-marker\\n'\n"))
        self.assertTrue(wait_for(lambda: "terminal-marker" in session.scrollback))
        self.assertIn("printf 'terminal-marker\\n'", session.command_history)
        hits = manager.search_scrollback(session.id, "terminal-marker")
        self.assertTrue(hits)
        out = Path(tempfile.mkdtemp()) / "scrollback.txt"
        self.assertTrue(manager.export_scrollback(session.id, str(out)))
        self.assertIn("terminal-marker", out.read_text())
        manager.close_session(session.id)

    def test_multiple_sessions_have_independent_lifecycle(self):
        manager = self.make_manager()
        first = manager.create_session("synthetic", command=["/bin/sh"])
        second = manager.create_session("synthetic", command=["/bin/sh"])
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
        session = manager.create_session("synthetic", command=["/bin/sh"])
        other = manager.create_session("synthetic", command=["/bin/sh"])
        self.assertTrue(manager.write(session.id, "sleep 30\n"))
        time.sleep(0.2)
        self.assertTrue(manager.interrupt(session.id))
        time.sleep(0.2)
        self.assertIsNone(session.process.poll())
        self.assertIsNone(other.process.poll())
        self.assertTrue(manager.write(session.id, "printf 'after-interrupt\\n'\n"))
        self.assertTrue(wait_for(lambda: "after-interrupt" in session.scrollback))
        manager.close_session(session.id)
        manager.close_session(other.id)

    def test_closed_transport_is_not_misrepresented_as_running(self):
        manager = self.make_manager()
        session = manager.create_session("synthetic", command=["/bin/sh", "-c", "exit 7"])
        self.assertTrue(wait_for(lambda: session.state in (TerminalState.EXITED, TerminalState.INTERRUPTED)))
        self.assertNotEqual(session.state, TerminalState.ACTIVE)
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
        self.assertTrue(wait_for(lambda: session.state in (TerminalState.EXITED, TerminalState.INTERRUPTED)))


if __name__ == "__main__":
    unittest.main()
