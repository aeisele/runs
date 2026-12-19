"""Exercise the CLI and real Tab completion in disposable Unix terminals."""

import ctypes
import errno
import fcntl
import os
from pathlib import Path
import pty
import re
import select
import shutil
import signal
import struct
import sys
import tempfile
import termios
import time
from xml.sax.saxutils import quoteattr


SGR = re.compile(rb"\x1b\[[0-9;]*m")


def read_terminal(fd):
    try:
        return os.read(fd, 8192)
    except OSError as err:
        if err.errno == errno.EIO:  # Linux reports PTY hangup as EIO.
            return b""
        raise


def resize(fd, rows, columns):
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, columns, 0, 0))


def raw(data):
    """Send bytes once the prompt reads single keys. It discards anything
    typed before, so an earlier answer would be lost."""
    def send(fd):
        deadline = time.monotonic() + 5
        while termios.tcgetattr(fd)[3] & termios.ICANON:
            if time.monotonic() > deadline:
                raise AssertionError("the prompt never read single keys")
            time.sleep(0.001)
        os.write(fd, data)
    return send


def hang_up(fd):
    """Send the signal of a closing terminal but keep the terminal open."""
    os.killpg(os.tcgetpgrp(fd), signal.SIGHUP)
    time.sleep(0.2)


def answer_while_blocked(fd):
    """Hang up after the answer was read but before runs could print it."""
    terminal = os.open(f"/proc/{os.tcgetpgrp(fd)}/fd/0", os.O_RDWR | os.O_NOCTTY)
    try:
        termios.tcflow(terminal, termios.TCOOFF)
        raw(b"y")(fd)
        time.sleep(0.3)
        hang_up(fd)
        termios.tcflow(terminal, termios.TCOON)
    finally:
        os.close(terminal)


def watch(path):
    """Return a function that tells whether the file was opened since the
    last call. Only Linux reports this, elsewhere it returns None."""
    if sys.platform != "linux":
        return lambda: None
    libc = ctypes.CDLL(None, use_errno=True)
    fd = libc.inotify_init1(os.O_NONBLOCK | os.O_CLOEXEC)
    assert fd >= 0 and libc.inotify_add_watch(fd, os.fsencode(path), 0x20) >= 0  # IN_OPEN

    def opened():
        try:
            return bool(os.read(fd, 8192))
        except BlockingIOError:
            return False
    return opened


def session(directory, command, steps, expected_status=0, term="dumb", iflag=0, styled=False, env={}):
    """Match the steps against the output. Colors are removed first unless
    the steps check them."""
    pid, fd = pty.fork()
    if pid == 0:
        if iflag:
            mode = termios.tcgetattr(0)
            mode[0] |= iflag
            termios.tcsetattr(0, termios.TCSANOW, mode)
        os.chdir(directory)
        os.environ.pop("NO_COLOR", None)
        os.environ.update(HOME=str(directory), HISTFILE="/dev/null", TERM=term, **env)
        os.execvp(command[0], command)

    try:
        pending = b""
        for keys, expected in steps:
            if callable(keys):
                keys(fd)
            elif keys:
                os.write(fd, keys.encode())
            deadline = time.monotonic() + 15
            while expected.encode() not in pending:
                ready, _, _ = select.select([fd], [], [], max(0, deadline - time.monotonic()))
                if not ready:
                    raise AssertionError(f"{command}: expected {expected!r}, received {pending!r}")
                chunk = read_terminal(fd)
                if not chunk:
                    raise AssertionError(f"{command} exited early: {pending!r}")
                pending += chunk
                if not styled:
                    pending = SGR.sub(b"", pending)
            if expected:
                pending = pending.split(expected.encode(), 1)[1]
                if expected == "\x1b[?1049l":
                    # The normal screen and cursor must return before output.
                    deadline = time.monotonic() + 2
                    while not termios.tcgetattr(fd)[3] & termios.ICANON:
                        if time.monotonic() > deadline:
                            raise AssertionError("terminal still in character mode")
                        time.sleep(0.01)
        # Drain the terminal until the child exits. Closing a PTY can
        # block on macOS while it still has output for the parent.
        while time.monotonic() < deadline:
            done, status = os.waitpid(pid, os.WNOHANG)
            if done:
                pid = None
                code = os.waitstatus_to_exitcode(status)
                assert code == expected_status, (command, code, pending)
                return
            if select.select([fd], [], [], 0.05)[0]:
                chunk = read_terminal(fd)
                if chunk:
                    pending += chunk
                else:
                    time.sleep(0.01)
        raise AssertionError(f"{command} did not exit: {pending!r}")
    finally:
        os.close(fd)
        if pid:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)


def test(root):
    configs = root / ".run"
    configs.mkdir()
    for i, name in enumerate(["My App", "Danger $(touch PWN) & 'two'!", "Bingo"]):
        (configs / f"Test {i}.run.xml").write_text(
            f'<configuration name={quoteattr(name)} type="Application">'
            '<option name="MAIN_CLASS_NAME" value="demo.Main"/></configuration>'
        )
    (root / "settings.gradle").touch()
    wrapper = root / "gradlew"
    wrapper.write_text("#!/bin/sh\ntouch invoked\nexit 42\n")
    wrapper.chmod(0o755)
    # Only a terminal that can show colors gets them, per stream.
    number, code = "\x1b[36m[2]\x1b[0m \x1b[1mBingo\x1b[0m", "\x1b[1;31mE_CONFIG_NOT_FOUND\x1b[0m"
    session(root, ["runs", "show", "2"], [("", number)], term="xterm", styled=True)
    session(root, ["runs", "run", "x"], [("", code)], expected_status=3, term="xterm", styled=True)
    for term, env in [("dumb", {}), ("", {}), ("xterm", {"NO_COLOR": "1"})]:
        session(root, ["runs", "show", "2"], [("", "[2] Bingo")], term=term, styled=True, env=env)
        session(root, ["runs", "run", "x"], [("", "E_CONFIG_NOT_FOUND  ")], expected_status=3, term=term, styled=True, env=env)
    # One command that writes to both streams colors only the terminal.
    broken = configs / "broken.run.xml"
    broken.write_text("<")
    for redirect, plain, colored in [
        (">", "2  Bingo  ", "\x1b[1;31mE_INVALID_XML\x1b[0m"),
        ("2>", "E_INVALID_XML  ", "\x1b[36m2\x1b[0m  \x1b[1mBingo\x1b[0m"),
    ]:
        session(root, ["sh", "-c", f"runs list {redirect}../captured; cat ../captured"], [
            ("", colored),
            ("", plain),
        ], term="xterm", styled=True)
        assert b"\x1b" not in (root.parent / "captured").read_bytes()
    broken.unlink()
    session(root, ["runs", "run", "2"], [
        ("", "\x1b[1mRun? [Y/n] \x1b[0m"),
        (raw(b"n"), "Cancelled"),
    ], expected_status=1, term="xterm", styled=True)
    # A narrow terminal wraps between arguments and stacks the list.
    narrow = ["sh", "-c", "stty cols 60 && exec runs \"$@\"", "sh"]
    session(root, narrow + ["list"], [
        ("", "Status\r\n   Full ID\r\n0  My App"),
        ("", "\r\n   intellij:.run/Test 0.run.xml#0\r\n"),
    ], term="xterm")
    session(root, narrow + ["show", "2"], [("", "-cp \\\r\n" + " " * 18 + "<main runtime classpath>")], term="xterm")
    # Output after the picker uses the size the terminal has by then.
    session(root, ["runs", "run"], [
        (lambda fd: resize(fd, 24, 120), "Enter run"),
        (lambda fd: resize(fd, 24, 48), "Enter run"),
        ("\r", "-cp \\\r\n" + " " * 18 + "<main runtime"),
        ("", "Run? [Y/n] "),
        (raw(b"n"), "Cancelled"),
    ], expected_status=1, term="xterm")
    # A dumb terminal cannot draw the picker. Ask for a selector instead.
    for command in [["runs"], ["runs", "run"]]:
        session(root, command, [("", "E_USAGE")], expected_status=2)
    # It can still answer the launch prompt. Only Enter or y continue.
    # Queued keys after another key, even a quick Escape, never confirm.
    for cancel in ["n", "\x03", "\x1b", "\x04", "x\r", "\x1bn\r"]:
        session(root, ["runs", "run", "2"], [
            ("", "Run [2] Bingo"),
            ("", "Run? [Y/n] "),
            (raw(cancel.encode()), "Cancelled"),
        ], expected_status=1)
    # Redirected stdout rules out the picker, but a launch still asks.
    session(root, ["sh", "-c", "exec runs run 2 > ../captured"], [
        ("", "Run? [Y/n] "),
        (raw(b"n"), "Cancelled"),
    ], expected_status=1)
    session(root, ["sh", "-c", "exec runs run > ../captured"], [("", "E_USAGE")], expected_status=2, term="xterm")
    # A terminal that strips the 8th bit must not turn 0xf9 into y or
    # 0x8d into Enter.
    for byte in [b"\xf9", b"\x8d"]:
        session(root, ["runs", "run", "2"], [
            ("", "Run? [Y/n] "),
            (raw(byte), "Cancelled"),
        ], expected_status=1, iflag=termios.ISTRIP)
    # Keys typed before the question appears are not an answer, even when
    # the terminal already turned them into y or Enter.
    for iflag, early in [(0, b"y"), (0, b"\r"), (termios.ISTRIP, b"\xf9"), (termios.ISTRIP, b"\x8d")]:
        session(root, ["runs", "run", "2"], [
            (lambda fd, early=early: os.write(fd, early), "Run? [Y/n] "),
            (raw(b"n"), "Cancelled"),
        ], expected_status=1, iflag=iflag)
    session(root, ["runs", "debug", "Bingo"], [
        ("", "suspend=y,address=127.0.0.1:5005"),
        ("", "Debug? [Y/n] "),
        (raw(b"q"), "Cancelled"),
    ], expected_status=1)
    # A closing terminal cancels the question, also right after the answer.
    session(root, ["runs", "run", "2"], [
        ("", "Run? [Y/n] "),
        (hang_up, "Cancelled"),
    ], expected_status=1)
    if sys.platform == "linux":
        session(root, ["runs", "run", "2"], [
            ("", "Run? [Y/n] "),
            (answer_while_blocked, "yes"),
            ("", "Cancelled"),
        ], expected_status=1)
    # Started with the signal ignored, runs keeps waiting for keys.
    ignoring = ["sh", "-c", "trap '' HUP; exec runs \"$@\"", "sh"]
    session(root, ignoring + ["run", "2"], [
        ("", "Run? [Y/n] "),
        (hang_up, ""),
        (raw(b"n"), "no"),
        ("", "Cancelled"),
    ], expected_status=1)
    session(root, ignoring + ["run"], [
        ("", "›    0  My App"),
        (hang_up, ""),
        ("\x1b[B", "›    1  Danger"),
        ("\x1b[B\r", "Run? [Y/n] "),
        (raw(b"n"), "Cancelled"),
    ], expected_status=1, term="xterm")
    assert not (root / "invoked").exists()

    session(root, ["runs"], [
        ("", "\x1b[?25l"),
        ("\x1b[B", "›    1  Danger"),
        ("/bing", "/ bing"),
        ("\r", "›    2  Bingo"),
        ("\r", "\x1b[?25h\x1b[?1049l"),
        ("", "[2] Bingo"),
    ], term="xterm-256color")
    # Choosing Run leads to the same summary and prompt as a selector.
    session(root, ["runs"], [
        ("", "[ Show ]"),
        ("\x1b[C", "[ Run ]"),
        ("\t", "[ Debug ]"),
        ("\x1b[D\r", "Run [0] My App"),
        ("", "Run? [Y/n] "),
        (raw(b"n"), "Cancelled"),
    ], expected_status=1, term="xterm")
    session(root, ["runs", "show"], [
        ("", "Enter show"),
        ("b", "[x] b Runnable only"),
        ("b", "[ ] b Runnable only"),
        (lambda fd: resize(fd, 6, 30), "Enlarge terminal"),
        (lambda fd: resize(fd, 24, 80), "Enter show"),
        ("\x1b[F\r", "[2] Bingo"),
    ], term="xterm")
    # w includes private entries, which takes a new scan and shifts the
    # numbers. i ignores unsupported settings. Both apply to the launch.
    private = root / ".idea" / "workspace.xml"
    private.parent.mkdir()
    private.write_text(
        '<project version="4"><component name="RunManager">'
        '<configuration name="Secret" type="Application">'
        '<option name="MAIN_CLASS_NAME" value="demo.Main"/>'
        '<option name="SHORTEN_COMMAND_LINE" value="ARGS_FILE"/><method v="2"/>'
        '</configuration></component></project>'
    )
    session(root, ["runs", "run"], [
        ("", "[ ] w Private"),
        ("w", "›    1  My App"),
        ("", "[x] w Private"),
        ("\x1b[A", "›    0  Secret"),
        ("", "SHORTEN_COMMAND_LINE"),
        ("i", "Ignoring SHORTEN_COMMAND_LINE"),
        ("", "[x] i Ignore unsupported"),
        ("\r", "Run [0] Secret"),
        ("", "private, saved"),
        ("", "Ignoring E_UNSUPPORTED_FIELD"),
        ("", "Run? [Y/n] "),
        (raw(b"n"), "Cancelled"),
    ], expected_status=1, term="xterm")
    # Nothing opens the private file before w.
    opened = watch(private)

    def expect_opened(expected):
        def check(fd):
            assert opened() in [expected, None], f"private file opened: {not expected}"
        return check

    session(root, ["runs"], [
        ("", "›    0  My App"),
        ("\x1b[Bbbi", "[x] i Ignore unsupported"),
        (expect_opened(False), ""),
        ("w", "Secret"),
        (expect_opened(True), ""),
        ("q", "\x1b[?25h\x1b[?1049l"),
    ], term="xterm")
    # Without the second toggle the same entry stays blocked.
    session(root, ["runs", "run", "--workspace"], [
        ("", "›    0  Secret"),
        ("\r", "E_UNSUPPORTED_FIELD"),
    ], expected_status=4, term="xterm")
    # The private file also marks a root, as with the flag.
    nested = root / "nested"
    (nested / ".idea").mkdir(parents=True)
    shutil.copy(private, nested / ".idea" / "workspace.xml")
    session(nested, ["runs", "show"], [
        ("", "›    0  My App"),
        ("w", "1/1"),
        ("", "›    0  Secret"),
        ("w", "3/3"),
        ("", "›    0  My App"),
        ("w", "›    0  Secret"),
        ("\r", "[0] Secret"),
        ("", "workspace.xml#0"),
    ], term="xterm")
    shutil.rmtree(nested)
    # A project with only private configurations has no root marker until
    # w asks for them, also from a directory below it.
    lonely = root.parent / "lonely"
    (lonely / ".idea").mkdir(parents=True)
    (lonely / "sub").mkdir()
    shutil.copy(private, lonely / ".idea" / "workspace.xml")
    for directory in [lonely, lonely / "sub"]:
        session(directory, ["runs", "show"], [
            ("", "No shared configurations. Press w"),
            ("\r", "No shared configurations. Press w"),
            ("w", "›    0  Secret"),
            ("w", "No shared configurations. Press w"),
            ("w", "›    0  Secret"),
            ("\r", "[0] Secret"),
        ], term="xterm")
    session(lonely, ["runs"], [
        ("", "No shared configurations. Press w"),
        ("q", "\x1b[?25h\x1b[?1049l"),
        ("", "E_CONFIG_NOT_FOUND"),
    ], expected_status=3, term="xterm")
    shutil.rmtree(lonely)
    shutil.rmtree(private.parent)
    for cancel in ["\x03", "\x1b", "q"]:
        session(root, ["runs", "run"], [
            ("", "Enter run"),
            (cancel, "\x1b[?25h\x1b[?1049l"),
        ], term="xterm")
    assert not (root / "invoked").exists()

    for shell in ["bash", "zsh"]:
        if not shutil.which(shell):
            print(f"{shell} not installed, completion test skipped")
            continue
        if shell == "bash":
            command = ["bash", "--noprofile", "--norc", "-i"]
            # Bash 3.2 cannot source a script from process substitution.
            init = 'eval "$(runs completion bash)"'
        else:
            command = ["zsh", "-f", "-i"]
            init = 'autoload -Uz compinit; compinit -i -D; source <(runs completion zsh)'
        # Wait until the shell is ready for each line, including exit.
        # Split the prompt in the input so terminal echo cannot match it.
        steps = [(init + "; PS1=RUNS''PROMPT\n", "RUNSPROMPT")]
        for keys, expected in [
            ('runs --root "project space" sh\tMy\t--j\t\n', '"index":0'),
            ('runs show --root project\\ space Dan\t\n', "[1] Danger"),
            ('runs --root "project space" show "Dan\t\n', "[1] Danger"),
            ('runs --root "project space" show intellij:.run/Test\\ 2\t\n', "[2] Bingo"),
            ('runs --root "project space" show "My\t\n', "[0] My App"),
            ('runs show 2 --root proj\t\n', "[2] Bingo"),
        ]:
            steps.extend([(keys, expected), ("", "RUNSPROMPT")])
        steps.append(("exit\n", ""))
        session(root.parent, command, steps)
        assert not (root.parent / "PWN").exists()
        assert not (root / "invoked").exists()
        print(f"{shell} completion passed")

    # A confirmed launch runs the wrapper.
    session(root, ["runs", "run", "2"], [
        ("", "Run? [Y/n] "),
        (raw(b"y"), "yes"),
        ("", "E_GRADLE_PROBE_FAILED"),
    ], expected_status=5)
    assert (root / "invoked").exists()

    # This fixture is a build invocation. Its wrapper gets the line typed
    # after the confirmation, even if it is already waiting in the input
    # queue and ends with the carriage return a terminal sends for Enter.
    # The terminal is back in line mode when it starts.
    (configs / "0.run.xml").write_text(
        '<configuration name="Input" type="GradleRunConfiguration">'
        '<ExternalSystemSettings><option name="externalProjectPath" value="$PROJECT_DIR$"/>'
        '<option name="taskNames"><list><option value="record"/></list></option>'
        '</ExternalSystemSettings></configuration>'
    )
    wrapper.write_text(
        "#!/bin/sh\n"
        "stty -a | grep -q ' icanon' && echo canonical\n"
        'read -r line\nprintf "child=%s\\n" "$line"\n'
    )
    session(root, ["runs", "run"], [
        ("", "Enter run"),
        ("\r", "Run [0] Input"),
        ("", "Run? [Y/n] "),
        (raw(b"\rsentinel\r"), "yes"),
        ("", "canonical"),
        ("", "child=sentinel"),
    ], term="xterm")

    # A launch uses the root, number and configuration shown after w. Each
    # wrapper records its own location, directory and arguments.
    def build(name, task):
        return (
            f'<configuration name="{name}" type="GradleRunConfiguration">'
            '<ExternalSystemSettings><option name="externalProjectPath" value="$PROJECT_DIR$"/>'
            f'<option name="taskNames"><list><option value="{task}"/></list></option>'
            '</ExternalSystemSettings></configuration>'
        )

    nested.mkdir()
    for directory in [root, nested]:
        (directory / ".idea").mkdir()
        (directory / ".idea" / "workspace.xml").write_text(
            '<project version="4"><component name="RunManager">'
            + build("Private", "private") + "</component></project>"
        )
        recorder = directory / "gradlew"
        recorder.write_text('#!/bin/sh\nprintf "%s|%s|%s" "$0" "$(pwd -P)" "$*" > "$(dirname "$0")/record"\n')
        recorder.chmod(0o755)

    def recorded(directory, task):
        real = directory.resolve()
        script, cwd, args = (directory / "record").read_text().split("|")
        assert (Path(script).resolve(), cwd, args) == (real / "gradlew", str(real), task), (script, cwd, args)
        (directory / "record").unlink()

    session(root, ["runs", "run"], [
        ("", "›    0  Input"),
        ("w", "›    1  Input"),
        ("\r", "Run [1] Input"),
        ("", "Run? [Y/n] "),
        (raw(b"y"), "yes"),
    ], term="xterm")
    recorded(root, "record")
    session(nested, ["runs", "run"], [
        ("", "›    0  Input"),
        ("w", "›    0  Private"),
        ("\r", "Run [0] Private"),
        ("", "Run? [Y/n] "),
        (raw(b"y"), "yes"),
    ], term="xterm")
    recorded(nested, "private")
    assert not (root / "record").exists()
    print("Terminal selection and stdin handoff passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        directory = Path(tmp)
        shutil.copy(sys.argv[1], directory / "runs")
        os.environ["PATH"] = str(directory) + os.pathsep + os.environ["PATH"]
        project = directory / "project space"
        project.mkdir()
        test(project)
